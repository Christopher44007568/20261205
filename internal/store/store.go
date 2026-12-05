package store

import (
	"errors"
	"sort"
	"sync"
)

// FieldSchema describes one form field. LTRHint marks fields whose values
// must always render LTR even inside an RTL document (email, code, numbers).
type FieldSchema struct {
	ID          string   `json:"id"`
	Type        string   `json:"type"`
	Label       string   `json:"label"`
	Required    bool     `json:"required"`
	Placeholder string   `json:"placeholder"`
	LTRHint     bool     `json:"ltrHint"`
	Options     []string `json:"options,omitempty"`
	MinLen      int      `json:"minLen,omitempty"`
}

// FormSchema is the layout definition for one business record.
type FormSchema struct {
	BusinessNo string        `json:"businessNo"`
	Title      string        `json:"title"`
	Fields     []FieldSchema `json:"fields"`
}

// Snapshot holds a persisted form state keyed by business number.
type Snapshot struct {
	BusinessNo string            `json:"businessNo"`
	Values     map[string]string `json:"values"`
	Errors     map[string]string `json:"errors"`
	UpdatedAt  string            `json:"updatedAt"`
}

// Store is an in-memory store of schemas and saved snapshots.
type Store struct {
	mu        sync.RWMutex
	schemas   map[string]FormSchema
	snapshots map[string]Snapshot
}

func New() *Store {
	s := &Store{
		schemas:   map[string]FormSchema{},
		snapshots: map[string]Snapshot{},
	}
	for _, sc := range seedSchemas() {
		s.schemas[sc.BusinessNo] = sc
	}
	return s
}

func (s *Store) Schema(businessNo string) (FormSchema, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sc, ok := s.schemas[businessNo]
	if !ok {
		return FormSchema{}, errors.New("schema not found: " + businessNo)
	}
	return sc, nil
}

func (s *Store) ListBusinessNos() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	nos := make([]string, 0, len(s.schemas))
	for no := range s.schemas {
		nos = append(nos, no)
	}
	sort.Strings(nos)
	return nos
}

func (s *Store) SaveSnapshot(snap Snapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.snapshots[snap.BusinessNo] = snap
}

func (s *Store) GetSnapshot(businessNo string) (Snapshot, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	snap, ok := s.snapshots[businessNo]
	return snap, ok
}
