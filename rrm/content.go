package rrm

import "time"

// UpdateChapterContent 用新版章节替换旧版，并把该章节上的返回点与阅读进度全部重新映射。
func (m *Manager) UpdateChapterContent(newChapter Chapter) (*Chapter, []*ReturnPoint, error) {
	if m.state.Book == nil {
		return nil, nil, ErrNotFound
	}
	old, ok := m.state.Book.Chapters[newChapter.ID]
	if !ok {
		return nil, nil, ErrNotFound
	}
	if newChapter.Version <= old.Version {
		newChapter.Version = old.Version + 1
	}
	newChapter.Headings = newChapter.Headings[:0]
	for _, b := range newChapter.Blocks {
		if b.Heading {
			newChapter.Headings = append(newChapter.Headings, b.ID)
		}
	}
	stored := newChapter
	m.state.Book.Chapters[newChapter.ID] = &stored
	at := m.now()

	affected := []*ReturnPoint{}
	for _, p := range m.state.Points {
		if p.Current.ChapterID == newChapter.ID && p.Status != StatusDismissed && p.Status != StatusConsumed {
			m.remapPoint(p, old, &stored, at)
			affected = append(affected, p)
		}
	}
	sortPointsByID(affected)

	if prog, ok := m.state.Progress[newChapter.ID]; ok {
		m.remapProgress(prog, old, &stored, at)
	}
	if err := m.persist(); err != nil {
		return nil, nil, err
	}
	return &stored, affected, nil
}

// DeleteChapter 删除章节：该章节上的返回点与进度回退到最近章节标题，并写明原因。
func (m *Manager) DeleteChapter(chapterID string) ([]*ReturnPoint, error) {
	if m.state.Book == nil {
		return nil, ErrNotFound
	}
	old, ok := m.state.Book.Chapters[chapterID]
	if !ok {
		return nil, ErrNotFound
	}
	delete(m.state.Book.Chapters, chapterID)
	remaining := sortChapters(m.state.Book.Chapters)
	target := nearestChapter(remaining, old.Order)
	at := m.now()

	affected := []*ReturnPoint{}
	for _, p := range m.state.Points {
		if p.Current.ChapterID != chapterID {
			continue
		}
		if p.Status == StatusDismissed || p.Status == StatusConsumed {
			continue
		}
		if target == nil {
			p.Status = StatusInvalid
			p.Reason = "章节已删除且全书无其他章节可回退"
			p.UpdatedAt = at
			affected = append(affected, p)
			continue
		}
		heading := firstHeading(target)
		p.History = append(p.History, RemapNote{
			At: at, FromBlock: p.Current.Anchor.BlockID, ToBlock: heading.ID,
			Reason: "原章节已删除，回退到最近章节《" + target.Title + "》的标题",
		})
		p.Current = Location{
			ChapterID: target.ID,
			Anchor: TextAnchor{
				Kind: AnchorHeading, BlockID: heading.ID, Quote: heading.Text, ScrollFraction: 0,
			},
		}
		p.Status = StatusFallback
		p.Reason = "原章节《" + old.Title + "》已删除，目标无法定位，落到最近章节标题"
		p.UpdatedAt = at
		affected = append(affected, p)
	}
	sortPointsByID(affected)

	if prog, ok := m.state.Progress[chapterID]; ok {
		if target == nil {
			delete(m.state.Progress, chapterID)
		} else {
			heading := firstHeading(target)
			prog.ChapterID = target.ID
			prog.ChapterVersion = target.Version
			prog.Anchor = TextAnchor{
				Kind: AnchorHeading, BlockID: heading.ID, Quote: heading.Text, ScrollFraction: 0,
			}
			prog.UpdatedAt = at
			delete(m.state.Progress, chapterID)
			m.state.Progress[target.ID] = prog
		}
	}
	if err := m.persist(); err != nil {
		return nil, err
	}
	return affected, nil
}

func firstHeading(ch *Chapter) Block {
	for _, b := range ch.Blocks {
		if b.Heading {
			return b
		}
	}
	if len(ch.Blocks) > 0 {
		return ch.Blocks[0]
	}
	return Block{ID: "heading:" + ch.ID, Heading: true, Text: ch.Title}
}

func (m *Manager) remapProgress(prog *ReadingProgress, old, newChapter *Chapter, at time.Time) {
	oldIndex := -1
	if old != nil {
		oldIndex, _ = blockAt(old, prog.Anchor.BlockID)
	}
	anchor, _, reason := remapAnchor(newChapter, prog.Anchor, oldIndex)
	prog.Anchor = anchor
	prog.ChapterVersion = newChapter.Version
	prog.UpdatedAt = at
	_ = reason
}
