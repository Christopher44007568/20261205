// Package store persists audit pages, per-combo results and findings to a
// single JSON file. All operations are guarded by a RWMutex so the HTTP layer
// can serve concurrent requests safely.
package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var ErrNotFound = errors.New("record not found")

// ErrUnresolved is returned when cleanup would delete open findings.
var ErrUnresolved = errors.New("unresolved findings cannot be deleted")

type Store struct {
	mu   sync.RWMutex
	path string
	data *State
}

// Open loads the state file, creating an empty one when it does not exist.
func Open(path string) (*Store, error) {
	s := &Store{path: path, data: newState()}
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(raw, s.data); err != nil {
			return nil, err
		}
		s.data.ensureMaps()
	case os.IsNotExist(err):
		if err := s.persistLocked(); err != nil {
			return nil, err
		}
	default:
		return nil, err
	}
	return s, nil
}

func (s *State) ensureMaps() {
	if s.Pages == nil {
		s.Pages = map[string]*PageRecord{}
	}
	if s.Findings == nil {
		s.Findings = map[string]*Finding{}
	}
	if s.Combos == nil {
		s.Combos = map[string]*ComboResult{}
	}
}

// ContentVersion hashes page content so clients can tell whether a page
// changed after being edited.
func ContentVersion(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])[:12]
}

func ComboKey(pageID, viewportID string, zoom float64) string {
	return strings.Join([]string{pageID, viewportID, formatZoom(zoom)}, "|")
}

func formatZoom(z float64) string {
	// 1.25, 1.5, 2 keep a stable textual form for map keys and URLs.
	return strconv.FormatFloat(z, 'f', 2, 64)
}

func (s *Store) persistLocked() error {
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

// UpsertPage registers or refreshes a page record from its current content.
func (s *Store) UpsertPage(id, title, path string, content []byte) *PageRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	version := ContentVersion(content)
	rec, ok := s.data.Pages[id]
	if !ok {
		rec = &PageRecord{ID: id, Path: path}
		s.data.Pages[id] = rec
	}
	rec.Title = title
	rec.Version = version
	rec.Size = len(content)
	rec.UpdatedAt = time.Now().UTC()
	_ = s.persistLocked()
	return rec
}

func (s *Store) ListPages() []*PageRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*PageRecord, 0, len(s.data.Pages))
	for _, p := range s.data.Pages {
		cp := *p
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *Store) GetPage(id string) (*PageRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.data.Pages[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *p
	return &cp, nil
}

// GetCombo returns the stored result only when both the page version and the
// engine version match the request. A stale result forces a rerun.
func (s *Store) GetCombo(pageID, pageVersion, viewportID, engineVersion string, zoom float64) (*ComboResult, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c, ok := s.data.Combos[ComboKey(pageID, viewportID, zoom)]
	if !ok {
		return nil, false
	}
	if c.PageVersion != pageVersion || c.EngineVersion != engineVersion {
		return nil, false
	}
	cp := *c
	return &cp, true
}

// SaveCombo replaces one combo result and its findings. Findings that were
// already marked resolved keep their status when the same defect is detected
// again on an unchanged element, so manual triage survives a rerun.
func (s *Store) SaveCombo(result *ComboResult, findings []*Finding) ([]*Finding, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := ComboKey(result.PageID, result.ViewportID, result.Zoom)
	if old, ok := s.data.Combos[key]; ok {
		for _, id := range old.FindingIDs {
			if f, exists := s.data.Findings[id]; exists && f.Status == "open" {
				delete(s.data.Findings, id)
			}
		}
	}
	now := time.Now().UTC()
	saved := make([]*Finding, 0, len(findings))
	ids := make([]string, 0, len(findings))
	incomingSeen := map[string]bool{}
	for _, f := range findings {
		identity := f.Kind + "|" + f.Element.Selector
		if incomingSeen[identity] {
			continue
		}
		incomingSeen[identity] = true
		f.DetectedAt = now
		f.UpdatedAt = now
		if f.Status == "" {
			f.Status = "open"
		}
		if prior := s.findPriorLocked(f); prior != nil {
			f.ID = prior.ID
			f.Status = prior.Status
			f.DetectedAt = prior.DetectedAt
		}
		if f.ID == "" {
			f.ID = s.newFindingIDLocked(f)
		}
		s.data.Findings[f.ID] = f
		ids = append(ids, f.ID)
		saved = append(saved, cloneFinding(f))
	}
	result.FindingIDs = ids
	result.RanAt = now
	s.data.Combos[key] = result
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return saved, nil
}

// findPriorLocked matches a freshly detected finding against a resolved one
// from the same element/kind/combo, keeping triage state across reruns.
func (s *Store) findPriorLocked(incoming *Finding) *Finding {
	for _, f := range s.data.Findings {
		if f.Status != "resolved" {
			continue
		}
		same := f.PageID == incoming.PageID &&
			f.ViewportID == incoming.ViewportID &&
			f.Zoom == incoming.Zoom &&
			f.Kind == incoming.Kind &&
			f.Element.Selector == incoming.Element.Selector
		if same {
			return f
		}
	}
	return nil
}

func (s *Store) newFindingIDLocked(f *Finding) string {
	base := strings.Join([]string{
		f.PageID, f.ViewportID, formatZoom(f.Zoom), f.Kind, f.Element.Selector,
	}, "|")
	sum := sha256.Sum256([]byte(base))
	id := "f_" + hex.EncodeToString(sum[:])[:10]
	for n := 1; ; n++ {
		if _, taken := s.data.Findings[id]; !taken {
			return id
		}
		id = id + "_" + strconv.Itoa(n)
	}
}

func cloneFinding(f *Finding) *Finding {
	cp := *f
	cp.Evidence.Values = map[string]float64{}
	for k, v := range f.Evidence.Values {
		cp.Evidence.Values[k] = v
	}
	return &cp
}

func (s *Store) ListFindings(status string) []*Finding {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Finding, 0, len(s.data.Findings))
	for _, f := range s.data.Findings {
		if status != "" && f.Status != status {
			continue
		}
		out = append(out, cloneFinding(f))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// FindingsByIDs returns stored findings in the requested order; missing IDs
// are simply skipped.
func (s *Store) FindingsByIDs(ids []string) []*Finding {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Finding, 0, len(ids))
	for _, id := range ids {
		if f, ok := s.data.Findings[id]; ok {
			out = append(out, cloneFinding(f))
		}
	}
	return out
}

func (s *Store) SetFindingStatus(id, status string) (*Finding, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.data.Findings[id]
	if !ok {
		return nil, ErrNotFound
	}
	f.Status = status
	f.UpdatedAt = time.Now().UTC()
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return cloneFinding(f), nil
}

// Cleanup removes resolved findings and the combo rows that no longer carry
// any open findings. Open findings always block deletion of their combo.
func (s *Store) Cleanup() (removed int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	blocked := map[string]bool{}
	for _, f := range s.data.Findings {
		if f.Status == "open" {
			blocked[ComboKey(f.PageID, f.ViewportID, f.Zoom)] = true
		}
	}
	if len(blocked) > 0 {
		return removed, ErrUnresolved
	}
	removed = len(s.data.Findings)
	s.data.Findings = map[string]*Finding{}
	s.data.Combos = map[string]*ComboResult{}
	if err := s.persistLocked(); err != nil {
		return 0, err
	}
	return removed, nil
}

// Snapshot returns a deep-ish copy used by the dashboard summary endpoint.
func (s *Store) Snapshot() *State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := &State{Pages: map[string]*PageRecord{}, Findings: map[string]*Finding{}, Combos: map[string]*ComboResult{}}
	for k, v := range s.data.Pages {
		p := *v
		cp.Pages[k] = &p
	}
	for k, v := range s.data.Findings {
		cp.Findings[k] = cloneFinding(v)
	}
	for k, v := range s.data.Combos {
		c := *v
		cp.Combos[k] = &c
	}
	return cp
}
