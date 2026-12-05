package rrm

import (
	"fmt"
	"time"
)

// CreatePointInput 是创建返回点的入参。
type CreatePointInput struct {
	BookID  string
	Source  SourceTag
	Ref     string
	Chapter string
	Anchor  TextAnchor
}

// CreateReturnPoint 记录脚注、术语或搜索结果的返回点。
func (m *Manager) CreateReturnPoint(in CreatePointInput) (*ReturnPoint, error) {
	if m.state.Book == nil || m.state.Book.ID != in.BookID {
		return nil, fmt.Errorf("rrm: book %s not found", in.BookID)
	}
	ch, err := m.Chapter(in.Chapter)
	if err != nil {
		return nil, err
	}
	if _, block := blockAt(ch, in.Anchor.BlockID); block == nil {
		return nil, fmt.Errorf("rrm: block %s not found in chapter %s", in.Anchor.BlockID, in.Chapter)
	}
	if err := validateSource(in.Source, in.Anchor.Kind); err != nil {
		return nil, err
	}
	in.Anchor.ScrollFraction = clampScroll(in.Anchor.ScrollFraction)
	now := m.now()
	loc := Location{ChapterID: in.Chapter, Anchor: in.Anchor}
	p := &ReturnPoint{
		ID:        m.nextID("pt"),
		BookID:    in.BookID,
		Source:    in.Source,
		Ref:       in.Ref,
		Original:  loc,
		Current:   loc,
		Status:    StatusActive,
		CreatedAt: now,
		UpdatedAt: now,
	}
	m.state.Points[p.ID] = p
	return p, m.persist()
}

func validateSource(src SourceTag, kind AnchorKind) error {
	switch src {
	case SourceFootnote:
		if kind != AnchorParagraph {
			return fmt.Errorf("rrm: footnote return point must anchor a paragraph")
		}
	case SourceTerm:
		if kind != AnchorSelection {
			return fmt.Errorf("rrm: term return point must anchor a selection")
		}
	case SourceSearch:
		// 搜索结果可以是段落或选区。
	default:
		return fmt.Errorf("rrm: unknown source %q", src)
	}
	return nil
}

// GetPoint 读取返回点。
func (m *Manager) GetPoint(id string) (*ReturnPoint, error) {
	p, ok := m.state.Points[id]
	if !ok {
		return nil, ErrNotFound
	}
	return p, nil
}

// ListPoints 按创建顺序返回返回点，可按状态过滤。
func (m *Manager) ListPoints(statuses ...PointStatus) []*ReturnPoint {
	filter := map[PointStatus]bool{}
	for _, s := range statuses {
		filter[s] = true
	}
	out := make([]*ReturnPoint, 0, len(m.state.Points))
	for _, p := range m.state.Points {
		if len(filter) == 0 || filter[p.Status] {
			out = append(out, p)
		}
	}
	sortPointsByID(out)
	return out
}

// ConsumeReturnPoint 表示用户已通过返回操作回到该点，标记为 consumed。
func (m *Manager) ConsumeReturnPoint(id string) (*ReturnPoint, error) {
	p, err := m.GetPoint(id)
	if err != nil {
		return nil, err
	}
	p.Status = StatusConsumed
	p.UpdatedAt = m.now()
	return p, m.persist()
}

// ClearInvalidPoints 清除失效（fallback 章节整体删除或 invalid）返回点，返回被清除的 ID。
func (m *Manager) ClearInvalidPoints() []string {
	removed := []string{}
	for id, p := range m.state.Points {
		if p.Status == StatusInvalid {
			delete(m.state.Points, id)
			removed = append(removed, id)
		}
	}
	sortIDs(removed)
	_ = m.persist()
	return removed
}

// DismissPoint 在恢复提示中放弃某返回点；刷新后不会再次恢复。
func (m *Manager) DismissPoint(id string) error {
	p, err := m.GetPoint(id)
	if err != nil {
		return err
	}
	p.Status = StatusDismissed
	p.UpdatedAt = m.now()
	return m.persist()
}

// remapPoint 在章节新版内容上重映射单个返回点。
func (m *Manager) remapPoint(p *ReturnPoint, oldChapter *Chapter, newChapter *Chapter, at time.Time) {
	if p.Current.ChapterID != newChapter.ID {
		return
	}
	oldIndex := -1
	if oldChapter != nil {
		oldIndex, _ = blockAt(oldChapter, p.Current.Anchor.BlockID)
	}
	anchor, status, reason := remapAnchor(newChapter, p.Current.Anchor, oldIndex)
	note := RemapNote{
		At: at, FromBlock: p.Current.Anchor.BlockID, ToBlock: anchor.BlockID, Reason: reason,
	}
	p.History = append(p.History, note)
	p.Current = Location{ChapterID: newChapter.ID, Anchor: anchor}
	p.Status = status
	p.Reason = reason
	p.UpdatedAt = at
}
