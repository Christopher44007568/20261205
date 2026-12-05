package service

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"treetable/internal/treetbl"
)

// Parallel client traffic must be serialized by the store mutex without
// deadlocking, and every call (including failed ones) must reach the audit.
func TestConcurrentHTTPTraffic(t *testing.T) {
	store := treetbl.NewStore([]treetbl.Node{
		{ID: "r", Name: "root"},
		{ID: "a", ParentID: "r", Name: "alpha"},
		{ID: "b", ParentID: "r", Name: "beta"},
	})
	mux := http.NewServeMux()
	New(store, mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	var wg sync.WaitGroup
	for worker := 0; worker < 6; worker++ {
		wg.Add(1)
		go func(seed int) {
			defer wg.Done()
			client := &http.Client{}
			for i := 0; i < 25; i++ {
				id := []string{"a", "b", "missing"}[(seed+i)%3]
				req, _ := http.NewRequest("POST", srv.URL+"/api/toggle",
					bytes.NewBufferString(fmt.Sprintf(`{"id":%q}`, id)))
				req.Header.Set("Content-Type", "application/json")
				resp, err := client.Do(req)
				if err != nil {
					t.Error(err)
					return
				}
				resp.Body.Close()

				nav, _ := http.NewRequest("POST", srv.URL+"/api/navigate",
					bytes.NewBufferString(`{"key":"ArrowDown"}`))
				nav.Header.Set("Content-Type", "application/json")
				resp2, err := client.Do(nav)
				if err != nil {
					t.Error(err)
					return
				}
				resp2.Body.Close()
			}
		}(worker)
	}
	wg.Wait()

	store.Mu.RLock()
	entries := store.Audit()
	store.Mu.RUnlock()
	if want := 6 * 25 * 2; len(entries) != want {
		t.Fatalf("audit entries = %d, want %d", len(entries), want)
	}
	seqs := map[int]bool{}
	for _, e := range entries {
		if seqs[e.Seq] {
			t.Fatalf("duplicate audit seq %d", e.Seq)
		}
		seqs[e.Seq] = true
	}
	want := 6 * 25 * 2
	if !seqs[1] || !seqs[want] {
		t.Fatal("audit sequence must be contiguous from 1")
	}
}
