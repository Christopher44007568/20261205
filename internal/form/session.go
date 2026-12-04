package form

import (
	"fmt"
	"sync"
	"time"
)

// StaleCallbackPolicy decides what happens when a callback scheduled for an
// earlier session epoch arrives after close/re-entry. Only two behaviors are
// allowed: discard silently, or audit (record) then discard. Neither mutates
// current state.
type StaleCallbackPolicy string

const (
	PolicyDiscard StaleCallbackPolicy = "discard"
	PolicyAudit   StaleCallbackPolicy = "audit"
)

// CallbackAudit is the recorded trail of an expired callback.
type CallbackAudit struct {
	ID            string `json:"id"`
	FormID        string `json:"formId"`
	ExpectedEpoch int    `json:"expectedEpoch"`
	CurrentEpoch  int    `json:"currentEpoch"`
	ArrivedAt     string `json:"arrivedAt"`
	Outcome       string `json:"outcome"`
	Payload       string `json:"payload,omitempty"`
}

// Session is one live simulation of a form.
type Session struct {
	mu       sync.Mutex
	formID   string
	engine   *Engine
	analysis *Analysis
	epoch    int
	closed   bool
	policy   StaleCallbackPolicy
	audits   []CallbackAudit
}

// SessionManager owns live sessions, session epochs and the callback trail.
type SessionManager struct {
	mu       sync.Mutex
	store    *Store
	sessions map[string]*Session
	policy   StaleCallbackPolicy
}

// NewSessionManager wires persistence and the stale-callback policy.
func NewSessionManager(store *Store, policy StaleCallbackPolicy) *SessionManager {
	if policy == "" {
		policy = PolicyAudit
	}
	return &SessionManager{store: store, sessions: map[string]*Session{}, policy: policy}
}

// Open starts a fresh simulation or reloads a saved one after re-entry.
// Reloading increments the epoch so every pre-close callback is stale.
func (m *SessionManager) Open(d *FormDef) (*Session, error) {
	analysis := Analyze(d)
	m.mu.Lock()
	defer m.mu.Unlock()

	var engine *Engine
	var err error
	epoch := 1
	if snap, loadErr := m.store.LoadSnapshot(d.ID); loadErr == nil {
		engine, err = RestoreEngine(d, analysis, snap)
		epoch = snap.Epoch + 1
	} else {
		engine, err = NewEngine(d, analysis)
	}
	if err != nil {
		return nil, err
	}
	sess := &Session{
		formID:   d.ID,
		engine:   engine,
		analysis: analysis,
		epoch:    epoch,
		policy:   m.policy,
	}
	m.sessions[d.ID] = sess
	return sess, nil
}

// Get returns an open session.
func (m *SessionManager) Get(formID string) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[formID]
	if !ok {
		return nil, fmt.Errorf("no open session for form %q", formID)
	}
	return s, nil
}

// Close persists the exact current state and marks the session closed.
func (m *SessionManager) Close(formID string) (*Snapshot, error) {
	m.mu.Lock()
	s, ok := m.sessions[formID]
	m.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("no open session for form %q", formID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	snap := s.engine.Snapshot(s.epoch)
	if err := m.store.SaveSnapshot(snap); err != nil {
		return nil, err
	}
	// Drop the closed session so re-entry builds a fresh, unlocked object
	// under a new epoch instead of reusing this locked one.
	delete(m.sessions, formID)
	return snap, nil
}

// DeliverCallback applies a deferred callback only when its epoch matches the
// current open epoch. Expired callbacks are discarded, or recorded and then
// discarded; they never touch the engine.
func (m *SessionManager) DeliverCallback(formID, callbackID string, expectedEpoch int, at time.Time, payload string) (*CallbackAudit, bool) {
	m.mu.Lock()
	s, ok := m.sessions[formID]
	m.mu.Unlock()
	if !ok {
		return nil, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current := s.epoch
	if !s.closed && expectedEpoch == current {
		return nil, true
	}
	audit := CallbackAudit{
		ID: callbackID, FormID: formID,
		ExpectedEpoch: expectedEpoch, CurrentEpoch: current,
		ArrivedAt: at.UTC().Format(time.RFC3339Nano),
		Outcome:   string(s.policy), Payload: payload,
	}
	if s.policy == PolicyAudit {
		s.audits = append(s.audits, audit)
	}
	return &audit, false
}

// Audits exposes the recorded expired-callback trail for a session.
func (m *SessionManager) Audits(formID string) []CallbackAudit {
	m.mu.Lock()
	s, ok := m.sessions[formID]
	m.mu.Unlock()
	if !ok {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]CallbackAudit{}, s.audits...)
}

// Epoch reports the current epoch of an open session.
func (s *Session) Epoch() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.epoch
}

// Analysis returns the static report bound to this session.
func (s *Session) Analysis() *Analysis { return s.analysis }

// Engine returns the underlying simulation engine.
func (s *Session) Engine() *Engine { return s.engine }

// Lock and Unlock let the HTTP layer hold the session across an edit+view
// pair without another request interleaving.
func (s *Session) Lock()   { s.mu.Lock() }
func (s *Session) Unlock() { s.mu.Unlock() }
