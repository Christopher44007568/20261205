package treetbl

import (
	"sync"
	"testing"
)

// Concurrent toggles, navigation and audit reads must not race or corrupt
// the exception sets. All store access goes through its RWMutex, matching
// the HTTP handler contract. Run with `go test -race`.
func TestConcurrentAccess(t *testing.T) {
	s := newTestStore()
	ids := []string{"a", "a1", "a2", "b", "b1"}
	var wg sync.WaitGroup

	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func(seed int) {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				id := ids[(seed+i)%len(ids)]
				s.Mu.Lock()
				_ = s.Selection.Toggle(s.Tree, id)
				s.View.Navigate("ArrowDown")
				s.View.Navigate("ArrowRight")
				_ = s.Selection.State(s.Tree, id)
				s.Record(AuditEntry{Action: "concurrent", OK: true, Status: 200})
				s.Mu.Unlock()
				s.Mu.RLock()
				_ = s.Selection.IsChecked(s.Tree, id)
				_ = s.Audit()
				s.Mu.RUnlock()
			}
		}(worker)
	}
	wg.Wait()

	// The two exception sets must stay mutually exclusive.
	s.Mu.RLock()
	defer s.Mu.RUnlock()
	for id := range s.Selection.Checked {
		if s.Selection.Excluded[id] {
			t.Fatalf("node %s is both checked and excluded", id)
		}
	}
	if got := len(s.Audit()); got != 8*40 {
		t.Fatalf("audit count = %d, want %d", got, 8*40)
	}
}
