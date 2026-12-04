package form

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// ErrNotFound is returned for missing or tombstoned source objects.
var ErrNotFound = errors.New("source object not found")

// Tombstone records the saved result of deleting a source object. Once a form
// is deleted every read must observe the deletion, across restarts.
type Tombstone struct {
	ID        string `json:"id"`
	DeletedAt string `json:"deletedAt"`
	Reason    string `json:"reason,omitempty"`
}

// Store is the file-backed source-of-truth for form definitions, sessions and
// deletion records. All access is mutex guarded.
type Store struct {
	root string
	mu   sync.RWMutex
}

// NewStore prepares the on-disk layout.
func NewStore(root string) (*Store, error) {
	for _, sub := range []string{"forms", "sessions", "system"} {
		if err := os.MkdirAll(filepath.Join(root, sub), 0o755); err != nil {
			return nil, err
		}
	}
	return &Store{root: root}, nil
}

func (s *Store) formPath(id string) string { return filepath.Join(s.root, "forms", id+".json") }
func (s *Store) tombPath() string          { return filepath.Join(s.root, "system", "tombstones.json") }
func (s *Store) sessionPath(id string) string {
	return filepath.Join(s.root, "sessions", id+".json")
}

// SaveForm persists a form definition, refusing to resurrect a deleted one.
func (s *Store) SaveForm(d *FormDef) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.isDeletedLocked(d.ID) {
		return fmt.Errorf("form %q was deleted and cannot be recreated", d.ID)
	}
	return writeJSON(s.formPath(d.ID), d)
}

// GetForm reads a definition. Tombstoned ids behave as missing.
func (s *Store) GetForm(id string) (*FormDef, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.isDeletedLocked(id) {
		return nil, ErrNotFound
	}
	var d FormDef
	if err := readJSON(s.formPath(id), &d); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &d, nil
}

// ListForms returns the saved, non-deleted forms in id order.
func (s *Store) ListForms() ([]*FormDef, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entries, err := os.ReadDir(filepath.Join(s.root, "forms"))
	if err != nil {
		return nil, err
	}
	var out []*FormDef
	for _, en := range entries {
		if filepath.Ext(en.Name()) != ".json" {
			continue
		}
		id := en.Name()[:len(en.Name())-len(".json")]
		if s.isDeletedLocked(id) {
			continue
		}
		var d FormDef
		if err := readJSON(s.formPath(id), &d); err == nil {
			out = append(out, &d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// DeleteForm removes a source object and appends a persisted tombstone. The
// returned Tombstone is the exact saved result visible to subsequent reads.
func (s *Store) DeleteForm(id, at, reason string) (*Tombstone, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	stones, _ := s.readTombstonesLocked()
	for _, st := range stones {
		if st.ID == id {
			return &st, nil
		}
	}
	if err := os.Remove(s.formPath(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	stone := Tombstone{ID: id, DeletedAt: at, Reason: reason}
	stones = append(stones, stone)
	if err := writeJSON(s.tombPath(), stones); err != nil {
		return nil, err
	}
	if err := os.Remove(s.sessionPath(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return &stone, nil
}

// Tombstones returns the persisted deletion records.
func (s *Store) Tombstones() ([]Tombstone, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.readTombstonesLocked()
}

func (s *Store) isDeletedLocked(id string) bool {
	stones, err := s.readTombstonesLocked()
	if err != nil {
		return false
	}
	for _, st := range stones {
		if st.ID == id {
			return true
		}
	}
	return false
}

func (s *Store) readTombstonesLocked() ([]Tombstone, error) {
	var stones []Tombstone
	if err := readJSON(s.tombPath(), &stones); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	return stones, nil
}

// SaveSnapshot persists a closed session snapshot.
func (s *Store) SaveSnapshot(snap *Snapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeJSON(s.sessionPath(snap.FormID), snap)
}

// LoadSnapshot reads a persisted session snapshot.
func (s *Store) LoadSnapshot(formID string) (*Snapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var snap Snapshot
	if err := readJSON(s.sessionPath(formID), &snap); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &snap, nil
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}
