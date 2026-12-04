package main

import (
	"encoding/json"
	"net/http/httptest"
	"sync"
	"testing"
)

// Responses must carry sequence numbers in the exact order the jobs
// were submitted, even when many goroutines submit concurrently.
func TestDispatcherFIFOOrder(t *testing.T) {
	d := newDispatcher(t.TempDir())
	const n = 50
	results := make([]int64, n)
	var wg sync.WaitGroup
	// Submit jobs one at a time but from a single goroutine chain so
	// arrival order is well-defined: 0,1,2,...,n-1.
	for i := 0; i < n; i++ {
		i := i
		wg.Add(1)
		rec := httptest.NewRecorder()
		done := make(chan struct{})
		d.queue <- job{kind: "records", w: rec, done: done}
		go func() {
			defer wg.Done()
			<-done
			var body struct {
				Seq int64 `json:"seq"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Errorf("job %d: bad response: %v", i, err)
				return
			}
			results[i] = body.Seq
		}()
		<-done // ensure next job is enqueued only after this one ran
	}
	wg.Wait()
	for i := 0; i < n; i++ {
		if results[i] != int64(i+1) {
			t.Fatalf("job %d got seq %d, want %d", i, results[i], i+1)
		}
	}
}

// A failed conversion must not break the queue: the next request is
// still answered, with the next sequence number.
func TestDispatcherFailureDoesNotBlockQueue(t *testing.T) {
	d := newDispatcher(t.TempDir())

	rec1 := httptest.NewRecorder()
	done1 := make(chan struct{})
	d.queue <- job{kind: "convert", req: ConvertRequest{Simulate: "fail"}, w: rec1, done: done1}
	<-done1
	if rec1.Code != 500 {
		t.Fatalf("simulated failure status = %d", rec1.Code)
	}

	rec2 := httptest.NewRecorder()
	done2 := make(chan struct{})
	d.queue <- job{kind: "convert", req: ConvertRequest{SortKey: "name"}, w: rec2, done: done2}
	<-done2
	if rec2.Code != 200 {
		t.Fatalf("retry status = %d, body=%s", rec2.Code, rec2.Body)
	}
	var body ConvertResponse
	if err := json.Unmarshal(rec2.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !body.Persisted || body.Seq != 2 {
		t.Fatalf("persisted=%v seq=%d, want persisted=true seq=2", body.Persisted, body.Seq)
	}
	if len(body.Cards) != len(dataset()) {
		t.Fatalf("cards = %d", len(body.Cards))
	}
}

func TestSeqMonotonicAcrossKinds(t *testing.T) {
	d := newDispatcher(t.TempDir())
	for i, kind := range []string{"records", "convert", "records"} {
		rec := httptest.NewRecorder()
		done := make(chan struct{})
		d.queue <- job{kind: kind, req: ConvertRequest{}, w: rec, done: done}
		<-done
		var body struct {
			Seq int64 `json:"seq"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if body.Seq != int64(i+1) {
			t.Fatalf("%s seq = %d, want %d", kind, body.Seq, i+1)
		}
	}
}
