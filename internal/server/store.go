package server

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// Theme 是高对比度主题的可持久化部分。
type Theme struct {
	Foreground   string `json:"foreground"`
	Background   string `json:"background"`
	Border       string `json:"border"`
	FocusOutline string `json:"focusOutline"`
}

// Draft 是高对比度主题草稿：必须标明归属（OwnerID），
// 并支持跨会话继续处理（按 OwnerID 找回）。
type Draft struct {
	OwnerID   string `json:"ownerId"`
	Theme     Theme  `json:"theme"`
	UpdatedAt int64  `json:"updatedAt"`
}

// store 是按归属隔离的主题/草稿存储，带 JSON 文件持久化。
type store struct {
	mu     sync.Mutex
	path   string
	Themes map[string]Theme `json:"themes"`
	Drafts map[string]Draft `json:"drafts"`
}

func openStore(path string) (*store, error) {
	s := &store{
		path:   path,
		Themes: map[string]Theme{},
		Drafts: map[string]Draft{},
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, s); err != nil {
			return nil, err
		}
	}
	if s.Themes == nil {
		s.Themes = map[string]Theme{}
	}
	if s.Drafts == nil {
		s.Drafts = map[string]Draft{}
	}
	return s, nil
}

func (s *store) flushLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *store) getTheme(owner string) (Theme, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.Themes[owner]
	return t, ok
}

func (s *store) putTheme(owner string, t Theme) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Themes[owner] = t
	delete(s.Drafts, owner) // 主题落盘后草稿视为已处理完
	return s.flushLocked()
}

func (s *store) getDraft(owner string) (Draft, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.Drafts[owner]
	return d, ok
}

func (s *store) putDraft(d Draft) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Drafts[d.OwnerID] = d
	return s.flushLocked()
}

func (s *store) deleteDraft(owner string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.Drafts, owner)
	return s.flushLocked()
}
