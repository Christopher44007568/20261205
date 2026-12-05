// Package store holds the versioned catalog and the final submission history
// of the pseudo-localization preview data service.
//
// Browser-side imports/replays never write here: they stay in local staging.
// Only an explicit commit with the correct base data version appends a new
// committed revision.
package store

import (
	"errors"
	"sync"
	"time"
)

// StageStaging is the only stage allowed for imported/replayed local data.
const StageStaging = "staging"

// Record is one preview string carried in a commit.
type Record struct {
	ID             string `json:"id"`
	Key            string `json:"key,omitempty"`
	Source         string `json:"source"`
	Context        string `json:"context,omitempty"`
	Origin         string `json:"origin"`
	Stage          string `json:"stage"`
	Committed      bool   `json:"committed"`
	ClaimedVersion int64  `json:"claimedVersion,omitempty"`
	ImportedAt     string `json:"importedAt,omitempty"`
}

// Commit is an immutable final submission snapshot.
type Commit struct {
	Version         int64     `json:"version"`
	BaseDataVersion int64     `json:"baseDataVersion"`
	CommittedAt     time.Time `json:"committedAt"`
	Note            string    `json:"note"`
	Ratio           float64   `json:"ratio"`
	PseudoEnabled   bool      `json:"pseudoEnabled"`
	RecordCount     int       `json:"recordCount"`
	Records         []Record  `json:"records,omitempty"`
}

// ConflictError is returned when a commit's base version is stale.
type ConflictError struct {
	CurrentDataVersion int64
}

func (e *ConflictError) Error() string {
	return "version conflict: base data version is stale"
}

// ErrNotFound is returned for unknown commit versions.
var ErrNotFound = errors.New("commit not found")

// Store is an in-memory versioned repository. History is retained for the
// lifetime of the process so the page can compare any two revisions.
type Store struct {
	mu          sync.RWMutex
	catalog     []Entry
	dataVersion int64
	commits     []Commit
}

// New creates a store seeded with the given catalog.
func New(catalog []Entry) *Store {
	return &Store{catalog: append([]Entry(nil), catalog...)}
}

// Catalog returns a defensive copy of the seed catalog.
func (s *Store) Catalog() []Entry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Entry(nil), s.catalog...)
}

// DataVersion is the current committed revision (0 before any commit).
func (s *Store) DataVersion() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.dataVersion
}

// Commit validates the optimistic base version and appends a new revision.
// Client-provided commit flags are normalized: a stored commit is final.
func (s *Store) Commit(base int64, note string, ratio float64, enabled bool, records []Record) (Commit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if base != s.dataVersion {
		return Commit{}, &ConflictError{CurrentDataVersion: s.dataVersion}
	}
	normalized := make([]Record, 0, len(records))
	for _, r := range records {
		r.Stage = "committed"
		r.Committed = true
		normalized = append(normalized, r)
	}
	s.dataVersion++
	c := Commit{
		Version:         s.dataVersion,
		BaseDataVersion: base,
		CommittedAt:     time.Now().UTC(),
		Note:            note,
		Ratio:           ratio,
		PseudoEnabled:   enabled,
		RecordCount:     len(normalized),
		Records:         normalized,
	}
	s.commits = append(s.commits, c)
	return c, nil
}

// CommitSummaries returns all commits newest-first without record payloads.
func (s *Store) CommitSummaries() []Commit {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Commit, 0, len(s.commits))
	for i := len(s.commits) - 1; i >= 0; i-- {
		c := s.commits[i]
		c.Records = nil
		out = append(out, c)
	}
	return out
}

// CommitAt returns the full commit for a version.
func (s *Store) CommitAt(version int64) (Commit, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, c := range s.commits {
		if c.Version == version {
			return c, true
		}
	}
	return Commit{}, false
}
