package task

import (
	"context"
	"sync"
	"time"
)

// Manager serializes task lifecycle changes and enforces generation-based
// staleness so an old response can never replace a newer confirmed result.
type Manager struct {
	mu      sync.Mutex
	nextID  int64
	active  map[int64]*Task
	archive map[int64]*Task
}

// NewManager creates an empty manager.
func NewManager() *Manager {
	return &Manager{
		active:  map[int64]*Task{},
		archive: map[int64]*Task{},
	}
}

// Submit starts fn in the background and returns the guarded task id.
func (m *Manager) Submit(fn ParseFunc) int64 {
	m.mu.Lock()
	m.nextID++
	id := m.nextID
	ctx, cancel := context.WithCancel(context.Background())
	task := &Task{
		id:         id,
		generation: 1,
		status:     StatusRunning,
		startedAt:  time.Now().UTC(),
		cancel:     cancel,
		done:       make(chan struct{}),
	}
	m.active[id] = task
	m.mu.Unlock()

	go m.run(task, ctx, fn)
	return id
}

func (m *Manager) run(task *Task, ctx context.Context, fn ParseFunc) {
	result, err := fn(ctx)

	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	task.finishedAt = now
	task.elapsedMS = now.Sub(task.startedAt).Milliseconds()

	if ctx.Err() == context.Canceled {
		// Cancellation wins: move the task to the archive and drop the
		// late-arriving result so it can never surface.
		task.status = StatusCanceled
		task.result = nil
		task.failure = ctx.Err()
		task.archived = true
		m.archive[task.id] = task
		delete(m.active, task.id)
		close(task.done)
		return
	}

	if err != nil {
		task.status = StatusFailed
		task.failure = err
		close(task.done)
		return
	}

	task.status = StatusCompleted
	task.result = result
	task.failure = nil
	close(task.done)
}

// Cancel aborts a running task and archives its slot.
func (m *Manager) Cancel(id int64) (Snapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	task, ok := m.active[id]
	if !ok {
		if archived, exists := m.archive[id]; exists {
			return archived.snapshot(), ErrFinished
		}
		return Snapshot{}, ErrNotFound
	}
	if task.status != StatusRunning {
		return task.snapshot(), ErrFinished
	}
	task.cancel()
	task.status = StatusCanceled
	task.archived = true
	task.finishedAt = time.Now().UTC()
	task.elapsedMS = task.finishedAt.Sub(task.startedAt).Milliseconds()
	task.failure = context.Canceled
	m.archive[id] = task
	delete(m.active, id)
	return task.snapshot(), nil
}

// Complete applies a worker response only when its generation is current and
// the task has not been confirmed. It guards against stale overwrites.
func (m *Manager) Complete(id, generation int64, result any) (Snapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	task, ok := m.active[id]
	if !ok {
		if archived, exists := m.archive[id]; exists {
			return archived.snapshot(), nil
		}
		return Snapshot{}, ErrNotFound
	}
	if generation != task.generation {
		return task.snapshot(), ErrConflict
	}
	if task.status == StatusConfirmed {
		return task.snapshot(), ErrConflict
	}
	task.result = result
	task.status = StatusCompleted
	return task.snapshot(), nil
}

// Confirm locks in the current result. Once confirmed, older Complete calls
// are rejected with ErrConflict instead of mutating the confirmed value.
func (m *Manager) Confirm(id, generation int64) (Snapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	task, ok := m.active[id]
	if !ok {
		if archived, exists := m.archive[id]; exists {
			return archived.snapshot(), nil
		}
		return Snapshot{}, ErrNotFound
	}
	if generation != task.generation {
		return task.snapshot(), ErrConflict
	}
	if task.status != StatusCompleted {
		return task.snapshot(), ErrConflict
	}
	task.status = StatusConfirmed
	return task.snapshot(), nil
}

// BumpGeneration invalidates any in-flight response for the task by advancing
// its generation. Existing workers keep their old generation and are rejected.
func (m *Manager) BumpGeneration(id int64) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	task, ok := m.active[id]
	if !ok {
		return 0, ErrNotFound
	}
	task.generation++
	return task.generation, nil
}

// Get returns the current snapshot, checking active tasks before archive.
func (m *Manager) Get(id int64) (Snapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if task, ok := m.active[id]; ok {
		return task.snapshot(), nil
	}
	if task, ok := m.archive[id]; ok {
		return task.snapshot(), nil
	}
	return Snapshot{}, ErrNotFound
}

// Wait blocks until the task leaves the running state or ctx expires.
func (m *Manager) Wait(ctx context.Context, id int64) (Snapshot, error) {
	m.mu.Lock()
	task, ok := m.active[id]
	if !ok {
		archived, exists := m.archive[id]
		m.mu.Unlock()
		if !exists {
			return Snapshot{}, ErrNotFound
		}
		return archived.snapshot(), nil
	}
	done := task.done
	m.mu.Unlock()

	select {
	case <-done:
	case <-ctx.Done():
	}
	return m.Get(id)
}

// ActiveIDs lists non-archived task ids in creation order.
func (m *Manager) ActiveIDs() []int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := make([]int64, 0, len(m.active))
	for id := range m.active {
		ids = append(ids, id)
	}
	for i := 1; i < len(ids); i++ {
		for j := i; j > 0 && ids[j-1] > ids[j]; j-- {
			ids[j-1], ids[j] = ids[j], ids[j-1]
		}
	}
	return ids
}

// Archived reports whether the task id has been moved to the archive.
func (m *Manager) Archived(id int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.archive[id]
	return ok
}
