package lab

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

var (
	ErrSampleNotFound = errors.New("sample not found")
	ErrRevisionStale  = errors.New("sample revision is stale")
	ErrSampleInvalid  = errors.New("sample content is invalid")
	ErrTextUntouched  = errors.New("sample text is unchanged")
)

const maxSampleHTMLBytes = 200 * 1024

var instanceSequence atomic.Uint64

// Catalog owns the immutable locale catalog and the editable sample fixtures.
// Responses are deep copies so a caller cannot mutate another request's data.
type Catalog struct {
	mu              sync.RWMutex
	samples         map[string]Sample
	sampleOrder     []string
	locales         []Locale
	strings         map[string]map[string]string
	catalogRevision int64
}

// NewCatalog builds the deterministic local catalog used by the server and
// tests. Edits are process-local and intentionally not persisted to disk.
func NewCatalog() *Catalog {
	samples, order := seedSamples()
	return &Catalog{
		samples:         samples,
		sampleOrder:     order,
		locales:         seedLocales(),
		strings:         seedStrings(),
		catalogRevision: 1,
	}
}

// Samples returns the current sample list in stable display order.
func (c *Catalog) Samples() []Sample {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.samplesLocked()
}

// Revision returns the current catalog revision.
func (c *Catalog) Revision() int64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.catalogRevision
}

// Snapshot creates a fresh request-scoped instance. Concurrent callers get
// distinct instance IDs and independent copies of every nested object.
func (c *Catalog) Snapshot(sampleID string) (Instance, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if sampleID == "" && len(c.sampleOrder) > 0 {
		sampleID = c.sampleOrder[0]
	}
	sample, ok := c.samples[sampleID]
	if !ok {
		return Instance{}, ErrSampleNotFound
	}
	return Instance{
		InstanceID:      nextInstanceID(),
		IssuedAt:        time.Now().UTC(),
		CatalogRevision: c.catalogRevision,
		Sample:          sample,
		Locales:         append([]Locale(nil), c.locales...),
		Strings:         cloneStrings(c.strings),
		Samples:         c.samplesLocked(),
	}, nil
}

// UpdateSample replaces a sample's HTML and advances both content and catalog
// revisions. Old measurements become provably stale through the hash/revision.
func (c *Catalog) UpdateSample(id string, update SampleUpdate) (Sample, error) {
	if len(update.HTML) == 0 || len(update.HTML) > maxSampleHTMLBytes {
		return Sample{}, ErrSampleInvalid
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	sample, ok := c.samples[id]
	if !ok {
		return Sample{}, ErrSampleNotFound
	}
	if update.ExpectedRevision != nil && *update.ExpectedRevision != sample.Revision {
		return Sample{}, ErrRevisionStale
	}
	if update.HTML == sample.HTML {
		return Sample{}, ErrTextUntouched
	}

	sample.HTML = update.HTML
	sample.Revision++
	sample.ContentHash = hashContent(update.HTML)
	c.samples[id] = sample
	c.catalogRevision++
	return sample, nil
}

func (c *Catalog) samplesLocked() []Sample {
	out := make([]Sample, 0, len(c.sampleOrder))
	for _, id := range c.sampleOrder {
		out = append(out, c.samples[id])
	}
	return out
}

func hashContent(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func cloneStrings(src map[string]map[string]string) map[string]map[string]string {
	out := make(map[string]map[string]string, len(src))
	for locale, values := range src {
		copied := make(map[string]string, len(values))
		for key, value := range values {
			copied[key] = value
		}
		out[locale] = copied
	}
	return out
}

func nextInstanceID() string {
	nonce := make([]byte, 6)
	_, _ = rand.Read(nonce)
	return fmt.Sprintf("wb-%06d-%s", instanceSequence.Add(1), hex.EncodeToString(nonce))
}
