package task

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestSubmitCompleteAndElapsed(t *testing.T) {
	manager := NewManager()
	id := manager.Submit(func(ctx context.Context) (any, error) {
		time.Sleep(5 * time.Millisecond)
		return "ok", nil
	})

	snapshot, err := manager.Wait(context.Background(), id)
	if err != nil {
		t.Fatalf("wait: %v", err)
	}
	if snapshot.Status != StatusCompleted {
		t.Fatalf("status = %s, want completed", snapshot.Status)
	}
	if snapshot.Result != "ok" {
		t.Fatalf("result = %v, want ok", snapshot.Result)
	}
	if snapshot.ElapsedMS <= 0 {
		t.Fatalf("response time not recorded: %d", snapshot.ElapsedMS)
	}
	if manager.Archived(id) {
		t.Fatal("completed task must remain active until canceled")
	}
}

func TestCancelArchivesAndDropsLateResult(t *testing.T) {
	manager := NewManager()
	released := make(chan struct{})
	id := manager.Submit(func(ctx context.Context) (any, error) {
		<-ctx.Done()
		close(released)
		return "late-result", ctx.Err()
	})

	snapshot, err := manager.Cancel(id)
	if err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if snapshot.Status != StatusCanceled || !snapshot.Archived {
		t.Fatalf("cancel snapshot wrong: %+v", snapshot)
	}

	// Give the worker time to observe cancellation and finish.
	select {
	case <-released:
	case <-time.After(time.Second):
		t.Fatal("worker did not observe cancellation")
	}

	final, err := manager.Wait(context.Background(), id)
	if err != nil {
		t.Fatalf("wait after cancel: %v", err)
	}
	if !manager.Archived(id) {
		t.Fatal("canceled task should be archived")
	}
	if final.Result != nil {
		t.Fatalf("late result must be dropped, got %v", final.Result)
	}
	if final.Status != StatusCanceled {
		t.Fatalf("status = %s, want canceled", final.Status)
	}
	if len(manager.ActiveIDs()) != 0 {
		t.Fatalf("no active tasks expected, got %v", manager.ActiveIDs())
	}
}

func TestConfirmedResultCannotBeReplacedByStaleRequest(t *testing.T) {
	manager := NewManager()
	id := manager.Submit(func(ctx context.Context) (any, error) {
		return "first", nil
	})
	snapshot, err := manager.Wait(context.Background(), id)
	if err != nil || snapshot.Status != StatusCompleted {
		t.Fatalf("unexpected snapshot %+v err=%v", snapshot, err)
	}

	// User confirms the current generation (1).
	confirmed, err := manager.Confirm(id, 1)
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if confirmed.Status != StatusConfirmed || confirmed.Result != "first" {
		t.Fatalf("confirm snapshot wrong: %+v", confirmed)
	}

	// An old request (same or earlier generation) tries to overwrite.
	if _, err := manager.Complete(id, 1, "stale-overwrite"); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}
	after, _ := manager.Get(id)
	if after.Result != "first" || after.Status != StatusConfirmed {
		t.Fatalf("confirmed result was replaced: %+v", after)
	}

	// Advancing the generation also rejects stale workers.
	newGen, err := manager.BumpGeneration(id)
	if err != nil {
		t.Fatalf("bump: %v", err)
	}
	if newGen != 2 {
		t.Fatalf("generation = %d, want 2", newGen)
	}
	if _, err := manager.Complete(id, 1, "even-older"); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict for old generation, got %v", err)
	}
	after2, _ := manager.Get(id)
	if after2.Result != "first" || after2.Generation != 2 {
		t.Fatalf("stale write mutated task: %+v", after2)
	}
}

func TestUnknownTaskAndFailure(t *testing.T) {
	manager := NewManager()
	if _, err := manager.Get(999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	boom := errors.New("boom")
	id := manager.Submit(func(ctx context.Context) (any, error) {
		return nil, boom
	})
	snapshot, err := manager.Wait(context.Background(), id)
	if err != nil {
		t.Fatalf("wait: %v", err)
	}
	if snapshot.Status != StatusFailed || snapshot.Error != "boom" {
		t.Fatalf("failure snapshot wrong: %+v", snapshot)
	}
}

func TestCancelFinishedTaskIsRejected(t *testing.T) {
	manager := NewManager()
	id := manager.Submit(func(ctx context.Context) (any, error) {
		return "done", nil
	})
	snapshot, err := manager.Wait(context.Background(), id)
	if err != nil || snapshot.Status != StatusCompleted {
		t.Fatalf("expected completed task, got %+v err=%v", snapshot, err)
	}

	if _, err := manager.Cancel(id); !errors.Is(err, ErrFinished) {
		t.Fatalf("expected ErrFinished, got %v", err)
	}
	after, _ := manager.Get(id)
	if after.Status != StatusCompleted || after.Archived {
		t.Fatalf("finished task must remain intact, got %+v", after)
	}

	// Confirmed tasks are likewise protected from cancellation.
	if _, err := manager.Confirm(id, 1); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if _, err := manager.Cancel(id); !errors.Is(err, ErrFinished) {
		t.Fatalf("confirmed task cancel should fail with ErrFinished, got %v", err)
	}
	confirmed, _ := manager.Get(id)
	if confirmed.Status != StatusConfirmed {
		t.Fatalf("status = %s, want confirmed", confirmed.Status)
	}
}
