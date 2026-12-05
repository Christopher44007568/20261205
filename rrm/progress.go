package rrm

import (
	"fmt"
	"sort"
)

// SaveProgress 保存某章节的阅读进度（段落/选区 + 滚动位置）。
func (m *Manager) SaveProgress(bookID, chapterID string, anchor TextAnchor) (*ReadingProgress, error) {
	if m.state.Book == nil || m.state.Book.ID != bookID {
		return nil, fmt.Errorf("rrm: book %s not found", bookID)
	}
	ch, err := m.Chapter(chapterID)
	if err != nil {
		return nil, err
	}
	if _, block := blockAt(ch, anchor.BlockID); block == nil {
		return nil, fmt.Errorf("rrm: block %s not found in chapter %s", anchor.BlockID, chapterID)
	}
	anchor.ScrollFraction = clampScroll(anchor.ScrollFraction)
	prog := &ReadingProgress{
		BookID:         bookID,
		ChapterID:      chapterID,
		ChapterVersion: ch.Version,
		Anchor:         anchor,
		UpdatedAt:      m.now(),
	}
	m.state.Progress[chapterID] = prog
	return prog, m.persist()
}

// GetProgress 读取章节阅读进度。
func (m *Manager) GetProgress(chapterID string) (*ReadingProgress, error) {
	p, ok := m.state.Progress[chapterID]
	if !ok {
		return nil, ErrNotFound
	}
	return p, nil
}

// ListProgress 返回全部章节的阅读进度，按章节顺序排列。
func (m *Manager) ListProgress() []*ReadingProgress {
	out := make([]*ReadingProgress, 0, len(m.state.Progress))
	for _, p := range m.state.Progress {
		out = append(out, p)
	}
	order := map[string]int{}
	if m.state.Book != nil {
		for id, ch := range m.state.Book.Chapters {
			order[id] = ch.Order
		}
	}
	sortPointsByID2(out, order)
	return out
}

// DismissProgress 放弃某章节进度；刷新页面不会重复恢复已放弃位置。
func (m *Manager) DismissProgress(chapterID string) error {
	if _, ok := m.state.Progress[chapterID]; !ok {
		return ErrNotFound
	}
	delete(m.state.Progress, chapterID)
	return m.persist()
}

func sortPointsByID2(items []*ReadingProgress, order map[string]int) {
	sort.Slice(items, func(i, j int) bool {
		oi, oki := order[items[i].ChapterID]
		oj, okj := order[items[j].ChapterID]
		if oki && okj && oi != oj {
			return oi < oj
		}
		return items[i].ChapterID < items[j].ChapterID
	})
}
