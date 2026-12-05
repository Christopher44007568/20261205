package server

import (
	"sort"
	"sync"

	"pluralboundary/internal/plural"
)

// APIVersion is the wire-format schema version. Every response carries it so
// clients can reject incompatible payloads.
const APIVersion = "1.0.0"

const maxVersionsPerLanguage = 20

// VersionedMatrix wraps a generated matrix with an opaque monotonic version.
type VersionedMatrix struct {
	SchemaVersion string            `json:"schemaVersion"`
	Language      string            `json:"language"`
	Version       int64             `json:"version"`
	GeneratedAt   string            `json:"generatedAt"`
	Matrix        *plural.Matrix    `json:"matrix"`
	Resolutions   map[string]string `json:"resolutions"`
}

type languageState struct {
	versions    []*VersionedMatrix
	nextVersion int64
	resolutions map[string]string // diagnostic ID -> idempotency key
}

// Store is the in-memory backend. All mutations take the lock so background
// refreshes never race with the two diagnostic queues.
type Store struct {
	mu     sync.Mutex
	states map[string]*languageState
}

// NewStore builds a store pre-seeded with one matrix version per builtin
// language.
func NewStore(languages []*plural.Language) *Store {
	s := &Store{states: map[string]*languageState{}}
	for _, lang := range languages {
		state := &languageState{
			nextVersion: 1,
			resolutions: map[string]string{},
		}
		state.versions = append(state.versions, s.build(lang, state))
		s.states[lang.Tag] = state
	}
	return s
}

func (s *Store) build(lang *plural.Language, state *languageState) *VersionedMatrix {
	matrix := plural.BuildMatrix(lang)
	vm := &VersionedMatrix{
		SchemaVersion: APIVersion,
		Language:      lang.Tag,
		Version:       state.nextVersion,
		GeneratedAt:   nowUTC(),
		Matrix:        matrix,
		Resolutions:   map[string]string{},
	}
	state.nextVersion++
	for id, key := range state.resolutions {
		vm.Resolutions[id] = key
	}
	return vm
}

// Refresh regenerates the matrix for a language, producing a new version.
// Existing diagnostic resolutions are carried forward instead of being lost
// on background refresh.
func (s *Store) Refresh(lang *plural.Language) *VersionedMatrix {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.ensure(lang.Tag)
	vm := s.build(lang, state)
	state.versions = append(state.versions, vm)
	if len(state.versions) > maxVersionsPerLanguage {
		state.versions = state.versions[len(state.versions)-maxVersionsPerLanguage:]
	}
	return vm
}

func (s *Store) ensure(tag string) *languageState {
	state, ok := s.states[tag]
	if !ok {
		state = &languageState{nextVersion: 1, resolutions: map[string]string{}}
		s.states[tag] = state
	}
	return state
}

// Latest returns the newest matrix version for a language.
func (s *Store) Latest(tag string) (*VersionedMatrix, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.states[tag]
	if !ok || len(state.versions) == 0 {
		return nil, false
	}
	return state.versions[len(state.versions)-1], true
}

// Version returns a specific matrix version for a language.
func (s *Store) Version(tag string, version int64) (*VersionedMatrix, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.states[tag]
	if !ok {
		return nil, false
	}
	for _, vm := range state.versions {
		if vm.Version == version {
			return vm, true
		}
	}
	return nil, false
}

// Versions lists retained version numbers for a language, newest last.
func (s *Store) Versions(tag string) []int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.states[tag]
	if !ok {
		return nil
	}
	out := make([]int64, 0, len(state.versions))
	for _, vm := range state.versions {
		out = append(out, vm.Version)
	}
	return out
}

// Resolve records a user action against one diagnostic. The idempotency key
// makes retries safe: repeating the same key never duplicates the effect.
// The returned bool reports whether this call actually changed state.
func (s *Store) Resolve(tag, diagnosticID, idempotencyKey string) (bool, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.ensure(tag)
	if existing, ok := state.resolutions[diagnosticID]; ok {
		return false, existing
	}
	if idempotencyKey == "" {
		idempotencyKey = "key-" + diagnosticID
	}
	state.resolutions[diagnosticID] = idempotencyKey
	return true, idempotencyKey
}

// IsResolved reports whether a diagnostic has been handled.
func (s *Store) IsResolved(tag, diagnosticID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.states[tag]
	if !ok {
		return false
	}
	_, ok = state.resolutions[diagnosticID]
	return ok
}

// Tags returns all language tags currently held by the store, sorted.
func (s *Store) Tags() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.states))
	for tag := range s.states {
		out = append(out, tag)
	}
	sort.Strings(out)
	return out
}
