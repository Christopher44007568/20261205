package rrm

import (
	"fmt"
	"time"
)

// ClockFunc 便于可复现样例注入固定时间。
type ClockFunc func() time.Time

// NewManager 从 Store 装载状态；now 为 nil 时使用系统时钟。
func NewManager(store Store, now ClockFunc) (*Manager, error) {
	if store == nil {
		store = NewMemoryStore()
	}
	state, err := store.Load()
	if err != nil {
		return nil, err
	}
	if now == nil {
		now = time.Now
	}
	return &Manager{store: store, now: now, state: *state}, nil
}

func (m *Manager) persist() error {
	return m.store.Save(&m.state)
}

func (m *Manager) nextID(prefix string) string {
	m.state.Counters[prefix]++
	return fmt.Sprintf("%s-%04d", prefix, m.state.Counters[prefix])
}

// UpsertBook 创建或替换书籍的元数据（保留章节内容）。
func (m *Manager) UpsertBook(id, title string) (*Book, error) {
	if m.state.Book == nil || m.state.Book.ID != id {
		m.state.Book = &Book{ID: id, Title: title, Chapters: map[string]*Chapter{}}
	} else {
		m.state.Book.Title = title
	}
	return m.state.Book, m.persist()
}

// Book 返回当前书籍。
func (m *Manager) Book() *Book {
	return m.state.Book
}

// PutChapter 写入某章节的新版本内容，version 单调递增。
func (m *Manager) PutChapter(chapter Chapter) (*Chapter, error) {
	if m.state.Book == nil {
		return nil, fmt.Errorf("rrm: book not initialized")
	}
	if chapter.ID == "" {
		return nil, fmt.Errorf("rrm: chapter id required")
	}
	chapter.Headings = chapter.Headings[:0]
	for _, b := range chapter.Blocks {
		if b.Heading {
			chapter.Headings = append(chapter.Headings, b.ID)
		}
	}
	if old, ok := m.state.Book.Chapters[chapter.ID]; ok && chapter.Version <= old.Version {
		return nil, fmt.Errorf("rrm: chapter %s version %d must be greater than %d",
			chapter.ID, chapter.Version, old.Version)
	}
	stored := chapter
	m.state.Book.Chapters[chapter.ID] = &stored
	return &stored, m.persist()
}

// Chapter 读取章节内容。
func (m *Manager) Chapter(id string) (*Chapter, error) {
	if m.state.Book == nil {
		return nil, ErrNotFound
	}
	ch, ok := m.state.Book.Chapters[id]
	if !ok {
		return nil, ErrNotFound
	}
	return ch, nil
}

// Snapshot 导出完整状态，供页面做可复现比较与调试。
func (m *Manager) Snapshot() snapshot {
	return m.state
}
