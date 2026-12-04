// Package store persists font-flicker detection data in a local JSON file.
//
// The store keeps measurement records even after the underlying font resource
// is soft-deleted, and enforces idempotent step traces so retried detection
// runs never execute or record the same step twice.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Diagnostic codes shared by the Go backend and the browser detector.
const (
	DiagnosticOK           = "ok"
	DiagnosticMissingFont  = "missing-font"
	DiagnosticTimeout      = "timeout"
	DiagnosticMissingGlyph = "missing-glyph"
)

// Step statuses.
const (
	StepSuccess = "success"
	StepFailure = "failure"
)

var ErrNotFound = errors.New("record not found")

// FontResource describes a downloadable font under observation.
type FontResource struct {
	ID        string `json:"id"`
	Family    string `json:"family"`
	URL       string `json:"url"`
	Format    string `json:"format"`
	Active    bool   `json:"active"`
	Size      int64  `json:"size"`
	Checksum  string `json:"checksum"`
	CreatedAt string `json:"createdAt"`
	DeletedAt string `json:"deletedAt,omitempty"`
}

// Box is the measured geometry of one text region.
type Box struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Snapshot captures a region under one font state (fallback or final).
type Snapshot struct {
	FontUsed    string    `json:"fontUsed"`
	Box         Box       `json:"box"`
	LineHeight  float64   `json:"lineHeight"`
	InkRatio    float64   `json:"inkRatio"`
	GlyphWidths []float64 `json:"glyphWidths"`
	TakenAt     string    `json:"takenAt"`
}

// LayoutStats quantifies geometry displacement caused by font substitution.
type LayoutStats struct {
	DeltaX        float64 `json:"deltaX"`
	DeltaY        float64 `json:"deltaY"`
	DeltaWidth    float64 `json:"deltaWidth"`
	DeltaHeight   float64 `json:"deltaHeight"`
	MaxShift      float64 `json:"maxShift"`
	ShiftedGlyphs int     `json:"shiftedGlyphs"`
}

// ReadabilityStats quantifies glyph-coverage and ink changes.
type ReadabilityStats struct {
	SampledChars  int      `json:"sampledChars"`
	MissingChars  int      `json:"missingChars"`
	CoverageRatio float64  `json:"coverageRatio"`
	InkDelta      float64  `json:"inkDelta"`
	AffectedRunes []string `json:"affectedRunes"`
}

// Measurement is one detection result for a resource/strategy/region triple.
type Measurement struct {
	ID          string           `json:"id"`
	ResourceID  string           `json:"resourceId"`
	Strategy    string           `json:"strategy"`
	RegionID    string           `json:"regionId"`
	Diagnostic  string           `json:"diagnostic"`
	Confirmed   bool             `json:"confirmed"`
	Fallback    Snapshot         `json:"fallback"`
	Final       *Snapshot        `json:"final,omitempty"`
	Layout      LayoutStats      `json:"layout"`
	Readability ReadabilityStats `json:"readability"`
	RunID       string           `json:"runId"`
	UpdatedAt   string           `json:"updatedAt"`
}

// StepRecord is a traceable success/failure entry for one run step.
type StepRecord struct {
	RunID      string `json:"runId"`
	ResourceID string `json:"resourceId"`
	StepKey    string `json:"stepKey"`
	Status     string `json:"status"`
	Attempt    int    `json:"attempt"`
	DurationMs int64  `json:"durationMs"`
	ErrorCode  string `json:"errorCode,omitempty"`
	Message    string `json:"message,omitempty"`
	StartedAt  string `json:"startedAt"`
	EndedAt    string `json:"endedAt"`
}

type fileData struct {
	Resources    []FontResource `json:"resources"`
	Measurements []Measurement  `json:"measurements"`
	Steps        []StepRecord   `json:"steps"`
}

// Store is a mutex-guarded JSON file store.
type Store struct {
	mu   sync.RWMutex
	path string
	data fileData
}

// Open loads (or initialises) the store at path.
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(raw, &s.data); err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
	case errors.Is(err, os.ErrNotExist):
		s.data = fileData{Resources: []FontResource{}, Measurements: []Measurement{}, Steps: []StepRecord{}}
	default:
		return nil, err
	}
	return s, nil
}

func (s *Store) flushLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func nowISO() string { return time.Now().UTC().Format(time.RFC3339Nano) }

// ListResources returns resources; includeDeleted keeps soft-deleted fonts.
func (s *Store) ListResources(includeDeleted bool) []FontResource {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]FontResource, 0, len(s.data.Resources))
	for _, r := range s.data.Resources {
		if !r.Active && !includeDeleted {
			continue
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// CreateResource inserts a new font resource.
func (s *Store) CreateResource(r FontResource) (FontResource, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.data.Resources {
		if existing.ID == r.ID {
			return FontResource{}, fmt.Errorf("resource %q already exists", r.ID)
		}
	}
	if r.CreatedAt == "" {
		r.CreatedAt = nowISO()
	}
	r.Active = true
	s.data.Resources = append(s.data.Resources, r)
	return r, s.flushLocked()
}

// SoftDeleteResource marks a font deleted but retains every measurement.
func (s *Store) SoftDeleteResource(id string) (FontResource, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Resources {
		if s.data.Resources[i].ID == id {
			s.data.Resources[i].Active = false
			s.data.Resources[i].DeletedAt = nowISO()
			err := s.flushLocked()
			return s.data.Resources[i], err
		}
	}
	return FontResource{}, ErrNotFound
}
