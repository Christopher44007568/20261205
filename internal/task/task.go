package task

import (
	"context"
	"errors"
	"time"
)

// Status is the lifecycle state of a parse task.
type Status string

const (
	StatusPending   Status = "pending"
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusFailed    Status = "failed"
	StatusConfirmed Status = "confirmed"
	StatusCanceled  Status = "canceled"
)

// ErrNotFound is returned for unknown task ids.
var ErrNotFound = errors.New("task: not found")

// ErrConflict means an old request tried to overwrite a newer confirmed state.
var ErrConflict = errors.New("task: stale request cannot replace confirmed result")

// ErrFinished means the task already left the running state and cannot be canceled.
var ErrFinished = errors.New("task: task already finished and cannot be canceled")

// ParseFunc is the unit of work a task coordinates. Implementations must
// respect ctx so cancellation is observed promptly.
type ParseFunc func(ctx context.Context) (any, error)

// Snapshot is the externally visible state of a task.
type Snapshot struct {
	ID         int64     `json:"id"`
	Generation int64     `json:"generation"`
	Status     Status    `json:"status"`
	Result     any       `json:"result,omitempty"`
	Error      string    `json:"error,omitempty"`
	StartedAt  time.Time `json:"started_at"`
	ElapsedMS  int64     `json:"elapsed_ms"`
	Archived   bool      `json:"archived"`
}

// Task tracks one parse request and its guarding generation number.
type Task struct {
	id         int64
	generation int64
	status     Status
	result     any
	failure    error
	startedAt  time.Time
	finishedAt time.Time
	elapsedMS  int64
	archived   bool

	cancel context.CancelFunc
	done   chan struct{}
}

func (t *Task) snapshot() Snapshot {
	s := Snapshot{
		ID:         t.id,
		Generation: t.generation,
		Status:     t.status,
		Result:     t.result,
		StartedAt:  t.startedAt,
		ElapsedMS:  t.elapsedMS,
		Archived:   t.archived,
	}
	if t.failure != nil {
		s.Error = t.failure.Error()
	}
	return s
}

// Elapsed returns the recorded response time.
func (t *Task) Elapsed() time.Duration {
	return time.Duration(t.elapsedMS) * time.Millisecond
}
