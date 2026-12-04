package store

import (
	"errors"
	"sort"
	"sync"
	"time"
)

// ErrNotFound means the business ID has no sample records. It is deliberately
// distinct from transport-level failures simulated by FailBizIDs.
var ErrNotFound = errors.New("no sample record for business id")

// Store is a goroutine-safe in-memory catalogue.
type Store struct {
	mu         sync.RWMutex
	samples    map[string][]Sample
	selections map[string]ConfirmedSelection
	failBizIDs map[string]bool
	clock      func() time.Time
}

// New builds a store pre-loaded with demo catalogue data.
func New() *Store {
	s := &Store{
		samples:    map[string][]Sample{},
		selections: map[string]ConfirmedSelection{},
		failBizIDs: map[string]bool{},
		clock:      time.Now,
	}
	s.seed()
	return s
}

// SetFail toggles simulated upstream/interface failure for a business ID.
func (s *Store) SetFail(bizID string, fail bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if fail {
		s.failBizIDs[bizID] = true
	} else {
		delete(s.failBizIDs, bizID)
	}
}

// Failing reports whether a business ID currently simulates an interface failure.
func (s *Store) Failing(bizID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.failBizIDs[bizID]
}

// Latest returns the newest revision for a business ID.
func (s *Store) Latest(bizID string) (*Sample, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	revs, ok := s.samples[bizID]
	if !ok || len(revs) == 0 {
		return nil, ErrNotFound
	}
	latest := revs[len(revs)-1]
	return &latest, nil
}

// History returns all stored revisions, newest first.
func (s *Store) History(bizID string) ([]Sample, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	revs, ok := s.samples[bizID]
	if !ok || len(revs) == 0 {
		return nil, ErrNotFound
	}
	out := make([]Sample, len(revs))
	copy(out, revs)
	sort.Slice(out, func(i, j int) bool { return out[i].Revision > out[j].Revision })
	return out, nil
}

// Publish adds a new revision and returns it.
func (s *Store) Publish(bizID string, components []Component) Sample {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := 1
	if existing := s.samples[bizID]; len(existing) > 0 {
		next = existing[len(existing)-1].Revision + 1
	}
	sample := Sample{
		BizID:       bizID,
		Revision:    next,
		PublishedAt: s.clock().UTC(),
		Components:  components,
	}
	s.samples[bizID] = append(s.samples[bizID], sample)
	return sample
}

// Confirm stores a locked selection. An existing selection cannot be silently
// overwritten: callers must Release it first.
func (s *Store) Confirm(sel ConfirmedSelection) (ConfirmedSelection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := selectionKey(sel.BizID, sel.ComponentID)
	if existing, ok := s.selections[key]; ok {
		return existing, errors.New("selection already confirmed; release before changing")
	}
	sel.ConfirmedAt = s.clock().UTC()
	s.selections[key] = sel
	return sel, nil
}

// Selection reads the confirmed selection for a component, if any.
func (s *Store) Selection(bizID, componentID string) (ConfirmedSelection, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sel, ok := s.selections[selectionKey(bizID, componentID)]
	return sel, ok
}

// SelectionsFor returns every confirmed selection under a business ID.
func (s *Store) SelectionsFor(bizID string) []ConfirmedSelection {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ConfirmedSelection, 0)
	for _, sel := range s.selections {
		if sel.BizID == bizID {
			out = append(out, sel)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ComponentID < out[j].ComponentID })
	return out
}

// Release unlocks a confirmed selection so it can be replaced.
func (s *Store) Release(bizID, componentID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := selectionKey(bizID, componentID)
	if _, ok := s.selections[key]; !ok {
		return false
	}
	delete(s.selections, key)
	return true
}
