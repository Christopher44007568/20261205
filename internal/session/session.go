package session

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"

	"multilang-compare/internal/compare"
)

// CreateInput carries the initial compare payload for a session.
type CreateInput struct {
	BaseLocale    string           `json:"baseLocale"`
	Locales       []compare.Bundle `json:"locales"`
	Terms         []compare.Term   `json:"terms"`
	HiddenLocales []string         `json:"hiddenLocales,omitempty"`
	LengthWarnPct int              `json:"lengthWarnPct,omitempty"`
}

// Session serializes all mutations with a mutex so two entry points can
// operate concurrently without losing updates or corrupting version numbers.
type Session struct {
	mu            sync.Mutex
	state         State
	lastRequest   compare.Request
	lastSource    string
	lastEntryID   string
	lengthWarnPct int
}

// Store keeps every live session keyed by id.
type Store struct {
	mu       sync.RWMutex
	sessions map[string]*Session
}

func NewStore() *Store {
	return &Store{sessions: map[string]*Session{}}
}

func newID(prefix string) string {
	buf := make([]byte, 6)
	_, _ = rand.Read(buf)
	return prefix + "-" + hex.EncodeToString(buf)
}

// Create validates and runs the first comparison, recording the entry point
// (source) so concurrent entries remain distinguishable in the history.
func (s *Store) Create(input CreateInput, source string) (*Session, compare.Response, string, error) {
	sess := &Session{lengthWarnPct: input.LengthWarnPct}
	sess.state = State{
		ID:            newID("sess"),
		Version:       1,
		BaseLocale:    input.BaseLocale,
		Locales:       cloneBundles(input.Locales),
		Terms:         cloneTerms(input.Terms),
		HiddenLocales: append([]string(nil), input.HiddenLocales...),
		Directions:    map[string]Direction{},
		CreatedAt:     nowUTC(),
		UpdatedAt:     nowUTC(),
	}

	s.mu.Lock()
	s.sessions[sess.state.ID] = sess
	s.mu.Unlock()

	entryID := newID("cmp")
	resp, err := sess.runLocked(entryID, source)
	if err != nil {
		return nil, compare.Response{}, "", err
	}
	return sess, resp, entryID, nil
}

func (s *Store) Get(id string) (*Session, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sess, ok := s.sessions[id]
	if !ok {
		return nil, fmt.Errorf("session %q not found", id)
	}
	return sess, nil
}

// runLocked builds the compare request from current state and executes it.
// On failure the failing branch is recorded and the error surfaced so the
// client can retry locally.
func (s *Session) runLocked(entryID, source string) (compare.Response, error) {
	req := compare.Request{
		BaseLocale:    s.state.BaseLocale,
		Locales:       cloneBundles(s.state.Locales),
		Terms:         cloneTerms(s.state.Terms),
		HiddenLocales: append([]string(nil), s.state.HiddenLocales...),
		LengthWarnPct: s.lengthWarnPct,
	}
	s.lastRequest = req
	s.lastSource = source
	s.lastEntryID = entryID

	resp, err := compare.Run(req, entryID)
	if err != nil {
		s.state.FailedBranches = append(s.state.FailedBranches, FailedBranch{
			EntryID: entryID, Source: source,
			Reason: err.Error(), At: nowUTC(),
		})
		s.state.History = append(s.state.History,
			fmt.Sprintf("%s compare FAILED source=%s: %v", nowUTC(), source, err))
		return compare.Response{}, err
	}
	s.state.History = append(s.state.History,
		fmt.Sprintf("%s compare ok source=%s entry=%s version=%d diffs=%d",
			nowUTC(), source, entryID, s.state.Version, resp.TotalDiffs))
	return resp, nil
}

// Compare re-runs the comparison from current state and bumps the version.
func (s *Session) Compare(source string) (compare.Response, string, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Version++
	s.state.UpdatedAt = nowUTC()
	entryID := newID("cmp")
	resp, err := s.runLocked(entryID, source)
	if err != nil {
		return compare.Response{}, entryID, s.state.Version
	}
	return resp, entryID, s.state.Version
}

// Retry replays the last compare request after a failure. The original
// entry point and a fresh entry id are preserved in provenance.
func (s *Session) Retry() (compare.Response, string, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastEntryID == "" {
		return compare.Response{}, "", 0, fmt.Errorf("no prior request to retry")
	}
	entryID := newID("cmp")
	resp, err := s.runLocked(entryID, s.lastSource+"-retry")
	if err != nil {
		return compare.Response{}, entryID, s.state.Version, err
	}
	return resp, entryID, s.state.Version, nil
}

func cloneBundles(in []compare.Bundle) []compare.Bundle {
	out := make([]compare.Bundle, len(in))
	for i, bundle := range in {
		items := make(map[string]string, len(bundle.Items))
		for key, value := range bundle.Items {
			items[key] = value
		}
		out[i] = compare.Bundle{
			Locale: bundle.Locale, Name: bundle.Name, RTL: bundle.RTL, Items: items,
		}
	}
	return out
}

func cloneTerms(in []compare.Term) []compare.Term {
	out := make([]compare.Term, len(in))
	for i, term := range in {
		translations := make(map[string]string, len(term.Translations))
		for key, value := range term.Translations {
			translations[key] = value
		}
		out[i] = compare.Term{
			ID: term.ID, Source: term.Source, CaseSensitive: term.CaseSensitive,
			Translations: translations,
		}
	}
	return out
}
