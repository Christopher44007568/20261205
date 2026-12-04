// Package store keeps query history and unfinished drafts in memory, with
// ownership checks so one user can never restore another user's data.
package store

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

// ErrNotFound means no item exists with the given id.
var ErrNotFound = errors.New("record not found")

// ErrOwnerMismatch means the item belongs to another user and may not be
// read or restored by the caller.
var ErrOwnerMismatch = errors.New("record belongs to another user")

// Draft is an unfinished localized date-range selection.
type Draft struct {
	ID        string    `json:"id"`
	OwnerID   string    `json:"ownerId"`
	StartDate string    `json:"startDate"`
	EndDate   string    `json:"endDate"`
	Timezone  string    `json:"timezone"`
	Locale    string    `json:"locale"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Record is a completed query kept for the history view.
type Record struct {
	ID        string    `json:"id"`
	OwnerID   string    `json:"ownerId"`
	StartDate string    `json:"startDate"`
	EndDate   string    `json:"endDate"`
	Timezone  string    `json:"timezone"`
	Locale    string    `json:"locale"`
	StartUTC  string    `json:"startUtc"`
	EndUTC    string    `json:"endUtc"`
	CreatedAt time.Time `json:"createdAt"`
}

// LegacyOperation is the old on-disk replay format. OwnerID must match the
// importing user before the unfinished content is restored.
type LegacyOperation struct {
	SchemaVersion int    `json:"schemaVersion"`
	OwnerID       string `json:"ownerId"`
	StartDate     string `json:"startDate"`
	EndDate       string `json:"endDate"`
	Timezone      string `json:"timezone"`
	Locale        string `json:"locale"`
}

// Store is safe for concurrent use.
type Store struct {
	mu      sync.RWMutex
	records map[string]*Record
	drafts  map[string]*Draft
	order   []string // record ids, newest first
}

// New returns an empty store.
func New() *Store {
	return &Store{
		records: map[string]*Record{},
		drafts:  map[string]*Draft{},
	}
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// AddRecord stores a completed query owned by ownerID.
func (s *Store) AddRecord(ownerID string, r Record) Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	r.ID = newID()
	r.OwnerID = ownerID
	r.CreatedAt = time.Now().UTC()
	s.records[r.ID] = &r
	s.order = append([]string{r.ID}, s.order...)
	return r
}

// History returns the caller's records, newest first. Other users' records
// are never returned.
func (s *Store) History(ownerID string) []Record {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Record, 0, len(s.order))
	for _, id := range s.order {
		r := s.records[id]
		if r != nil && r.OwnerID == ownerID {
			out = append(out, *r)
		}
	}
	return out
}

// SaveDraft upserts an unfinished selection for the owner.
func (s *Store) SaveDraft(ownerID string, d Draft) Draft {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.drafts[d.ID]; ok && existing.OwnerID == ownerID {
		existing.StartDate = d.StartDate
		existing.EndDate = d.EndDate
		existing.Timezone = d.Timezone
		existing.Locale = d.Locale
		existing.UpdatedAt = time.Now().UTC()
		return *existing
	}
	d.ID = newID()
	d.OwnerID = ownerID
	d.UpdatedAt = time.Now().UTC()
	s.drafts[d.ID] = &d
	return d
}

// GetDraft returns a draft only when the caller owns it.
func (s *Store) GetDraft(ownerID, id string) (*Draft, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, ok := s.drafts[id]
	if !ok {
		return nil, ErrNotFound
	}
	if d.OwnerID != ownerID {
		return nil, ErrOwnerMismatch
	}
	copy := *d
	return &copy, nil
}

// ImportLegacy restores an old operation as a draft, but only after the
// embedded owner matches the importing user.
func (s *Store) ImportLegacy(ownerID string, op LegacyOperation) (*Draft, error) {
	if op.OwnerID == "" || op.OwnerID != ownerID {
		return nil, ErrOwnerMismatch
	}
	draft := s.SaveDraft(ownerID, Draft{
		StartDate: op.StartDate,
		EndDate:   op.EndDate,
		Timezone:  op.Timezone,
		Locale:    op.Locale,
	})
	return &draft, nil
}
