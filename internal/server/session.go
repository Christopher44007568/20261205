package server

import (
	"errors"
	"sync"
	"time"

	"placeholderchecker/internal/placeholder"
)

var (
	ErrSessionEnded = errors.New("会话已结束，不能重新写入状态")
	ErrStaleRequest = errors.New("请求已过期：检测到更新的修改")
	ErrSessionGone  = errors.New("会话不存在")
)

// State 是会话可序列化的纯数据部分，不含锁，可安全复制。
type State struct {
	ID          string    `json:"id"`
	FixtureID   string    `json:"fixtureId"`
	Version     string    `json:"version"`
	Source      string    `json:"source"`
	Translation string    `json:"translation"`
	Revision    int64     `json:"revision"`
	Ended       bool      `json:"ended"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// Session 保存一次翻译检查会话的全部可变状态。
type Session struct {
	mu sync.RWMutex
	State
	lastReport *placeholder.Report
}

// SessionStore 管理全部会话，并发安全。
type SessionStore struct {
	mu       sync.RWMutex
	sessions map[string]*Session
}

func NewSessionStore() *SessionStore {
	return &SessionStore{sessions: map[string]*Session{}}
}

func (s *SessionStore) Create(id, fixtureID, version, source, translation string) *Session {
	now := time.Now()
	session := &Session{
		State: State{
			ID: id, FixtureID: fixtureID, Version: version,
			Source: source, Translation: translation,
			Revision: 1, CreatedAt: now, UpdatedAt: now,
		},
	}
	s.mu.Lock()
	s.sessions[id] = session
	s.mu.Unlock()
	return session
}

func (s *SessionStore) Get(id string) (*Session, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	session, ok := s.sessions[id]
	if !ok {
		return nil, ErrSessionGone
	}
	return session, nil
}

// Snapshot 在锁内复制会话状态，避免向调用方暴露内部指针。
func (s *Session) Snapshot() State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.State
}

// ApplyCheck 执行一次检查并写入状态。
// baseRevision 为客户端持有的版本号；过期请求直接拒绝，避免旧结果覆盖新状态。
// 已结束的会话一律拒绝写入，保证结束后的请求不能重新改写状态。
func (s *Session) ApplyCheck(baseRevision int64, source, translation string, report *placeholder.Report) (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.Ended {
		return State{}, ErrSessionEnded
	}
	if baseRevision != 0 && baseRevision != s.Revision {
		return State{}, ErrStaleRequest
	}

	s.Source = source
	s.Translation = translation
	s.Revision++
	s.UpdatedAt = time.Now()
	s.lastReport = report

	return s.State, nil
}

// SwitchVersion 切换源文版本并触发占位符重新映射（重新扫描，Token ID 重新分配）。
func (s *Session) SwitchVersion(version, source string) (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Ended {
		return State{}, ErrSessionEnded
	}
	s.Version = version
	s.Source = source
	s.Revision++
	s.UpdatedAt = time.Now()
	s.lastReport = nil
	return s.State, nil
}

// End 结束会话，结束后任何写操作都会被拒绝。
func (s *Session) End() (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Ended {
		return State{}, ErrSessionEnded
	}
	s.Ended = true
	s.UpdatedAt = time.Now()
	return s.State, nil
}

func (s *Session) LastReport() *placeholder.Report {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastReport
}

func (s *SessionStore) Delete(id string) {
	s.mu.Lock()
	delete(s.sessions, id)
	s.mu.Unlock()
}
