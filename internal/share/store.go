package share

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

var (
	ErrNotFound        = errors.New("not found")
	ErrVersionConflict = errors.New("version conflict")
)

// Store 是线程安全的内存存储。
// 所有状态变更都在互斥锁内完成，并同步写入历史。
type Store struct {
	mu sync.Mutex

	tasks       map[string]*Task
	checkpoints map[string][]*Checkpoint // taskID -> 快照
	history     map[string][]*HistoryEvent

	// idem 记录幂等键对应的任务 ID，重复请求直接返回同一任务。
	idem map[string]string
}

func NewStore() *Store {
	return &Store{
		tasks:       map[string]*Task{},
		checkpoints: map[string][]*Checkpoint{},
		history:     map[string][]*HistoryEvent{},
		idem:        map[string]string{},
	}
}

func newID(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func (s *Store) recordHistory(taskID, kind string, fromVer, toVer int, summary string) {
	s.history[taskID] = append(s.history[taskID], &HistoryEvent{
		ID:        newID("evt"),
		TaskID:    taskID,
		Kind:      kind,
		FromVer:   fromVer,
		ToVer:     toVer,
		Summary:   summary,
		CreatedAt: time.Now().UTC(),
	})
}

// CreateTask 创建任务；相同幂等键返回既有任务而不是新建。
func (s *Store) CreateTask(req ConstructRequest) (*Task, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if req.IdempotencyKey != "" {
		if id, ok := s.idem[req.IdempotencyKey]; ok {
			if t, ok := s.tasks[id]; ok {
				return cloneTask(t), true, nil
			}
		}
	}

	now := time.Now().UTC()
	task := &Task{
		ID:        newID("task"),
		CardID:    req.CardID,
		Title:     req.Title,
		Summary:   req.Summary,
		Link:      req.Link,
		Status:    StatusDraft,
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.tasks[task.ID] = task
	if req.IdempotencyKey != "" {
		s.idem[req.IdempotencyKey] = task.ID
	}
	s.recordHistory(task.ID, "create", 0, 1, "创建分享任务草稿")
	return cloneTask(task), false, nil
}

// GetTask 读取任务快照。
func (s *Store) GetTask(id string) (*Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tasks[id]
	if !ok {
		return nil, ErrNotFound
	}
	return cloneTask(t), nil
}

// UpdateTask 按字段更新并做乐观并发控制；版本不匹配返回 ErrVersionConflict。
func (s *Store) UpdateTask(id string, req UpdateRequest) (*Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	t, ok := s.tasks[id]
	if !ok {
		return nil, ErrNotFound
	}
	if t.Version != req.Version {
		return nil, ErrVersionConflict
	}

	fromVer := t.Version
	if req.Title != nil {
		t.Title = *req.Title
	}
	if req.Summary != nil {
		t.Summary = *req.Summary
	}
	if req.Link != nil {
		t.Link = *req.Link
	}
	if req.Status != nil {
		t.Status = *req.Status
	}
	t.Version++
	t.UpdatedAt = time.Now().UTC()
	s.recordHistory(t.ID, "update", fromVer, t.Version, "更新分享载荷字段")
	return cloneTask(t), nil
}

// AddCheckpoint 保存当前任务的不可变快照。
func (s *Store) AddCheckpoint(taskID, reason string) (*Checkpoint, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	t, ok := s.tasks[taskID]
	if !ok {
		return nil, ErrNotFound
	}
	cp := &Checkpoint{
		ID:        newID("cp"),
		TaskID:    taskID,
		Version:   t.Version,
		Title:     t.Title,
		Summary:   t.Summary,
		Link:      t.Link,
		Status:    t.Status,
		Reason:    reason,
		CreatedAt: time.Now().UTC(),
	}
	s.checkpoints[taskID] = append(s.checkpoints[taskID], cp)
	s.recordHistory(taskID, "checkpoint", t.Version, t.Version, "保存检查点: "+reason)
	return cp, nil
}

// ListCheckpoints 返回检查点（只读用途）。
func (s *Store) ListCheckpoints(taskID string) ([]*Checkpoint, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.tasks[taskID]; !ok {
		return nil, ErrNotFound
	}
	out := make([]*Checkpoint, len(s.checkpoints[taskID]))
	copy(out, s.checkpoints[taskID])
	return out, nil
}

// Rollback 用旧检查点整体恢复任务，包括临时稿（标题/摘要/链接）与状态。
func (s *Store) Rollback(taskID, checkpointID string) (*Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	t, ok := s.tasks[taskID]
	if !ok {
		return nil, ErrNotFound
	}
	var target *Checkpoint
	for _, cp := range s.checkpoints[taskID] {
		if cp.ID == checkpointID {
			target = cp
			break
		}
	}
	if target == nil {
		return nil, ErrNotFound
	}

	fromVer := t.Version
	t.Title = target.Title
	t.Summary = target.Summary
	t.Link = target.Link
	t.Status = target.Status
	t.Version++
	t.UpdatedAt = time.Now().UTC()
	s.recordHistory(t.ID, "rollback", fromVer, t.Version,
		"回退到检查点 v"+itoa(target.Version)+"，临时稿随原任务恢复")
	return cloneTask(t), nil
}

// ListHistory 返回历史事件，仅供查看。
func (s *Store) ListHistory(taskID string) ([]*HistoryEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.tasks[taskID]; !ok {
		return nil, ErrNotFound
	}
	out := make([]*HistoryEvent, len(s.history[taskID]))
	copy(out, s.history[taskID])
	return out, nil
}

func cloneTask(t *Task) *Task {
	c := *t
	return &c
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var b [20]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
