package rrm

import (
	"sort"
)

// BuildRestoreBundle 构造恢复提示数据。已放弃（dismissed）或已消费（consumed）的
// 返回点、已清除的进度都不会出现，因此刷新页面不会重复恢复已放弃位置。
// 若存在尚未关闭的快照，直接返回该冻结快照；否则按当前状态生成新快照。
func (m *Manager) BuildRestoreBundle(bookID string) (*RestoreSnapshot, error) {
	if m.state.Book == nil || m.state.Book.ID != bookID {
		return nil, ErrNotFound
	}
	if m.state.ActiveSnapID != "" {
		if snap, ok := m.state.Snapshots[m.state.ActiveSnapID]; ok && !snap.Closed {
			if m.snapshotStillLive(snap) {
				return snap, nil
			}
			// 快照中的实体已被放弃/消费（例如刷新后从持久化状态重新装载），
			// 旧快照不再有效，按当前状态重建，避免重复恢复已放弃位置。
			m.state.ActiveSnapID = ""
		}
	}

	snap := &RestoreSnapshot{
		ID:        m.nextID("snap"),
		BookID:    bookID,
		CreatedAt: m.now(),
		ItemState: map[string]string{},
	}

	points := m.ListPoints()
	for _, p := range points {
		if p.Status == StatusDismissed || p.Status == StatusConsumed {
			continue
		}
		snap.Items = append(snap.Items, RestoreItem{
			Point: p, Diffs: m.diffsForPoint(p), State: "pending",
		})
		snap.ItemState[p.ID] = "pending"
	}

	for _, prog := range m.ListProgress() {
		id := "progress:" + prog.ChapterID
		snap.Items = append(snap.Items, RestoreItem{
			Prog: prog, Diffs: m.diffsForProgress(prog), State: "pending",
		})
		snap.ItemState[id] = "pending"
	}
	snap.UnresolvedIDs = pendingIDs(snap.ItemState)

	m.state.Snapshots[snap.ID] = snap
	m.state.ActiveSnapID = snap.ID
	return snap, m.persist()
}

func pendingIDs(states map[string]string) []string {
	ids := make([]string, 0, len(states))
	for id, state := range states {
		if state == "pending" {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

// snapshotStillLive 检查快照中每个点/进度是否仍处于可恢复状态。
func (m *Manager) snapshotStillLive(snap *RestoreSnapshot) bool {
	for _, item := range snap.Items {
		id := itemIDOf(item)
		if item.Point != nil {
			p, ok := m.state.Points[id]
			if !ok || p.Status == StatusDismissed || p.Status == StatusConsumed {
				return false
			}
			continue
		}
		if item.Prog != nil {
			if _, ok := m.state.Progress[item.Prog.ChapterID]; !ok {
				return false
			}
		}
	}
	return true
}

// MarkVisible 在恢复提示对用户可见瞬间冻结快照，之后状态变化不改变该快照内容，
// 但未处理位置仍保留在 UnresolvedIDs 中。
func (m *Manager) MarkVisible(snapshotID string) (*RestoreSnapshot, error) {
	snap, ok := m.state.Snapshots[snapshotID]
	if !ok {
		return nil, ErrNotFound
	}
	snap.VisibleAt = m.now()
	return snap, m.persist()
}

// RestoreItem 标记恢复项已处理（恢复到该位置）。
func (m *Manager) RestoreItem(snapshotID, itemID string) (*RestoreSnapshot, error) {
	return m.updateItem(snapshotID, itemID, "restored")
}

// DismissItem 放弃恢复项；返回点会置为 dismissed，进度会被删除，刷新后不再恢复。
func (m *Manager) DismissItem(snapshotID, itemID string) (*RestoreSnapshot, error) {
	snap, err := m.updateItem(snapshotID, itemID, "dismissed")
	if err != nil {
		return nil, err
	}
	if p, ok := m.state.Points[itemID]; ok {
		p.Status = StatusDismissed
		p.UpdatedAt = m.now()
	} else {
		// 进度项 ID 形如 progress:chapterID。
		if chID, ok := trimPrefix(itemID, "progress:"); ok {
			delete(m.state.Progress, chID)
		}
	}
	if err := m.persist(); err != nil {
		return nil, err
	}
	return snap, nil
}

// CloseBundle 关闭恢复提示；未处理项保留在快照中以备后续查看。
func (m *Manager) CloseBundle(snapshotID string) (*RestoreSnapshot, error) {
	snap, ok := m.state.Snapshots[snapshotID]
	if !ok {
		return nil, ErrNotFound
	}
	snap.Closed = true
	if m.state.ActiveSnapID == snapshotID {
		m.state.ActiveSnapID = ""
	}
	return snap, m.persist()
}

// GetSnapshot 读取恢复快照。
func (m *Manager) GetSnapshot(id string) (*RestoreSnapshot, error) {
	snap, ok := m.state.Snapshots[id]
	if !ok {
		return nil, ErrNotFound
	}
	return snap, nil
}

func (m *Manager) updateItem(snapshotID, itemID, state string) (*RestoreSnapshot, error) {
	snap, ok := m.state.Snapshots[snapshotID]
	if !ok {
		return nil, ErrNotFound
	}
	if _, ok := snap.ItemState[itemID]; !ok {
		return nil, ErrNotFound
	}
	snap.ItemState[itemID] = state
	for i := range snap.Items {
		id := itemIDOf(snap.Items[i])
		if id == itemID {
			snap.Items[i].State = state
		}
	}
	snap.UnresolvedIDs = pendingIDs(snap.ItemState)
	return snap, m.persist()
}

func itemIDOf(item RestoreItem) string {
	if item.Point != nil {
		return item.Point.ID
	}
	if item.Prog != nil {
		return "progress:" + item.Prog.ChapterID
	}
	return ""
}

func trimPrefix(s, prefix string) (string, bool) {
	if len(s) > len(prefix) && s[:len(prefix)] == prefix {
		return s[len(prefix):], true
	}
	return "", false
}

// diffsForPoint 找出同一章节内不同来源（脚注/术语/搜索）返回点之间的位置差异，
// 恢复可见后这些差异来源仍保留在快照中。
func (m *Manager) diffsForPoint(target *ReturnPoint) []PositionDiff {
	diffs := []PositionDiff{}
	for _, other := range m.state.Points {
		if other.ID == target.ID || other.Source == target.Source {
			continue
		}
		if other.Current.ChapterID != target.Current.ChapterID {
			continue
		}
		if other.Status == StatusDismissed || other.Status == StatusConsumed {
			continue
		}
		diffs = append(diffs, PositionDiff{
			PointID:    other.ID,
			Source:     target.Source,
			FromSource: other.Source,
			ChapterA:   target.Current.ChapterID,
			ChapterB:   other.Current.ChapterID,
			ScrollA:    target.Current.Anchor.ScrollFraction,
			ScrollB:    other.Current.Anchor.ScrollFraction,
			Note:       "同章节内 " + string(target.Source) + " 与 " + string(other.Source) + " 的落点/滚动位置存在差异",
		})
	}
	sort.Slice(diffs, func(i, j int) bool { return diffs[i].PointID < diffs[j].PointID })
	return diffs
}

func (m *Manager) diffsForProgress(prog *ReadingProgress) []PositionDiff {
	diffs := []PositionDiff{}
	for _, p := range m.state.Points {
		if p.Current.ChapterID != prog.ChapterID {
			continue
		}
		if p.Status == StatusDismissed || p.Status == StatusConsumed {
			continue
		}
		diffs = append(diffs, PositionDiff{
			PointID:    p.ID,
			Source:     "progress",
			FromSource: p.Source,
			ChapterA:   prog.ChapterID,
			ChapterB:   p.Current.ChapterID,
			ScrollA:    prog.Anchor.ScrollFraction,
			ScrollB:    p.Current.Anchor.ScrollFraction,
			Note:       "阅读进度与 " + string(p.Source) + " 返回点的滚动位置存在差异",
		})
	}
	sort.Slice(diffs, func(i, j int) bool { return diffs[i].PointID < diffs[j].PointID })
	return diffs
}
