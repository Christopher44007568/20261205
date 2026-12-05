package service

import (
	"fmt"
	"sort"
	"sync"

	"linkedscroll/internal/data"
	"linkedscroll/internal/model"
)

// Manager owns the document catalog and all sessions. Each HTTP request only
// touches its own session, so concurrent clients stay fully isolated.
type Manager struct {
	mu       sync.RWMutex
	docs     map[string]*model.Document
	sessions map[string]*Session
	now      clock
}

// NewManager builds a manager backed by the demo catalog.
func NewManager() *Manager {
	return &Manager{
		docs:     data.Catalog(),
		sessions: make(map[string]*Session),
		now:      defaultClock,
	}
}

// Catalog lists the available documents in stable id order.
func (m *Manager) Catalog() []*model.Document {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ids := make([]string, 0, len(m.docs))
	for id := range m.docs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]*model.Document, 0, len(ids))
	for _, id := range ids {
		out = append(out, m.docs[id])
	}
	return out
}

// Document returns one catalog document.
func (m *Manager) Document(id string) (*model.Document, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	doc, ok := m.docs[id]
	return doc, ok
}

// CreateSession opens a new isolated session.
func (m *Manager) CreateSession(id, leftID, rightID string) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.docs[leftID]; !ok {
		return nil, fmt.Errorf("unknown left document %q", leftID)
	}
	if _, ok := m.docs[rightID]; !ok {
		return nil, fmt.Errorf("unknown right document %q", rightID)
	}
	if _, exists := m.sessions[id]; exists {
		return nil, fmt.Errorf("session %q already exists", id)
	}
	session := newSession(id, m.docs, leftID, rightID, m.now)
	m.sessions[id] = session
	return session, nil
}

// Session fetches an existing session.
func (m *Manager) Session(id string) (*Session, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	session, ok := m.sessions[id]
	return session, ok
}

// Traces returns the append-only audit trail of a session.
func (m *Manager) Traces(sessionID string) ([]TraceEvent, error) {
	session, ok := m.Session(sessionID)
	if !ok {
		return nil, fmt.Errorf("session %q not found", sessionID)
	}
	return session.trace.list(), nil
}

// Close removes a session and cancels any background work it owns.
func (m *Manager) Close(sessionID string) {
	m.mu.Lock()
	session, ok := m.sessions[sessionID]
	if ok {
		delete(m.sessions, sessionID)
	}
	m.mu.Unlock()
	if ok {
		session.mu.Lock()
		if session.activeJob != nil {
			session.activeJob.cancel()
		}
		session.mu.Unlock()
	}
}
