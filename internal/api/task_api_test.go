package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"localnumber/internal/task"
)

func TestTaskCreateConfirmRejectsStale(t *testing.T) {
	service := NewService()
	mux := http.NewServeMux()
	service.Routes(mux)

	rec := postJSON(t, mux, "/api/v2/tasks", map[string]string{
		"input":  "1.234.567,89",
		"locale": "de-DE",
	})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("create status = %d body=%s", rec.Code, rec.Body.String())
	}
	var created taskEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	// Wait for the background parse to complete.
	snapshot, err := service.Manager.Wait(context.Background(), created.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Status != task.StatusCompleted {
		t.Fatalf("status = %s, want completed", snapshot.Status)
	}

	confirm := postJSON(t, mux, "/api/v2/tasks/"+strconv.FormatInt(created.TaskID, 10)+"/confirm",
		map[string]int64{"generation": created.Generation})
	if confirm.Code != http.StatusOK {
		t.Fatalf("confirm status = %d body=%s", confirm.Code, confirm.Body.String())
	}

	// Bump generation, then an old generation confirm must be rejected.
	newGen, err := service.Manager.BumpGeneration(created.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	stale := postJSON(t, mux, "/api/v2/tasks/"+strconv.FormatInt(created.TaskID, 10)+"/confirm",
		map[string]int64{"generation": created.Generation})
	if stale.Code != http.StatusConflict {
		t.Fatalf("stale confirm status = %d, want 409", stale.Code)
	}

	final, _ := service.Manager.Get(created.TaskID)
	if final.Generation != newGen || final.Status != task.StatusConfirmed {
		t.Fatalf("confirmed state mutated by stale request: %+v", final)
	}
}

func TestTaskCancelArchives(t *testing.T) {
	service := NewService()
	mux := http.NewServeMux()
	service.Routes(mux)

	// A blocked worker keeps the task running until cancellation.
	id := service.Manager.Submit(func(ctx context.Context) (any, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v2/tasks/"+strconv.FormatInt(id, 10)+"/cancel", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("cancel status = %d body=%s", rec.Code, rec.Body.String())
	}
	var envelope taskEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Status != task.StatusCanceled || !envelope.Archived {
		t.Fatalf("cancel envelope wrong: %+v", envelope)
	}

	// Allow the worker goroutine to wind down.
	deadline := time.After(time.Second)
	for service.Manager.Archived(id) == false {
		select {
		case <-deadline:
			t.Fatal("task was not archived after cancellation")
		default:
			time.Sleep(time.Millisecond)
		}
	}
}
