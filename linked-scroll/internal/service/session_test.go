package service

import (
	"sync"
	"testing"
	"time"

	"linkedscroll/internal/model"
)

func testManager(t *testing.T) *Manager {
	t.Helper()
	return NewManager()
}

func TestCreateSessionAndSnapshot(t *testing.T) {
	manager := testManager(t)
	session, err := manager.CreateSession("s1", "alpha", "beta")
	if err != nil {
		t.Fatal(err)
	}
	view := session.Snapshot()
	if view.Strategy != model.StrategyChapter || view.Epoch != 1 {
		t.Fatalf("unexpected initial view: %+v", view)
	}
	if len(view.Table.Pairs) == 0 {
		t.Fatal("mapping table should be built on session creation")
	}
}

func TestPauseSkipsSyncAndRecordsReason(t *testing.T) {
	manager := testManager(t)
	session, _ := manager.CreateSession("s1", "alpha", "beta")

	session.SetPaused(true)
	position, skipEvent := session.MapOffset(model.Left, 100)
	if skipEvent == nil || skipEvent.Reason != SkipPaused {
		t.Fatalf("paused scroll must record %s, got %+v", SkipPaused, skipEvent)
	}
	if position.Reason != SkipPaused {
		t.Fatalf("position should carry pause reason, got %+v", position)
	}

	traces := session.trace.list()
	found := false
	for _, event := range traces {
		if event.Type == EventSyncSkipped && event.Reason == SkipPaused {
			found = true
		}
	}
	if !found {
		t.Fatal("pause skip event missing from trace")
	}
}

func TestStrategySwitchRebuildsMappingAndBumpsEpoch(t *testing.T) {
	manager := testManager(t)
	session, _ := manager.CreateSession("s1", "alpha", "beta")
	before := session.Snapshot().Epoch

	view, err := session.SetStrategy(model.StrategyOffset)
	if err != nil {
		t.Fatal(err)
	}
	if view.Epoch <= before {
		t.Fatalf("epoch should advance: before=%d after=%d", before, view.Epoch)
	}
	if view.Table.Strategy != model.StrategyOffset {
		t.Fatalf("table strategy not switched: %s", view.Table.Strategy)
	}

	traces := session.trace.list()
	var sawSwitch, sawRebuild bool
	for _, event := range traces {
		sawSwitch = sawSwitch || event.Type == EventStrategySwitched
		sawRebuild = sawRebuild || event.Type == EventMappingRebuilt
	}
	if !sawSwitch || !sawRebuild {
		t.Fatalf("strategy trace events missing: switch=%v rebuild=%v", sawSwitch, sawRebuild)
	}
}

func TestObjectSwitchCancelsInFlightSearch(t *testing.T) {
	manager := testManager(t)
	session, _ := manager.CreateSession("s1", "alpha", "beta")

	start, err := session.StartSearch("r1", model.Left, "mapping", 300*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if start.Boundary.CurrentEpoch != start.Epoch {
		t.Fatalf("boundary not aligned with start epoch: %+v", start)
	}

	if _, err := session.SetObject(model.Right, "delta"); err != nil {
		t.Fatal(err)
	}
	outcome := session.WaitForSearch("r1")
	if outcome.Status != "late" {
		t.Fatalf("expected late/canceled outcome, got %s", outcome.Status)
	}
	if outcome.Boundary == nil || outcome.Boundary.StaleEpoch >= outcome.Boundary.CurrentEpoch {
		t.Fatalf("dependency boundary not located for late result: %+v", outcome.Boundary)
	}
}

func TestSearchDeliveredWhenEpochStable(t *testing.T) {
	manager := testManager(t)
	session, _ := manager.CreateSession("s1", "alpha", "beta")

	if _, err := session.StartSearch("r2", model.Left, "时钟", 40*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	outcome := session.WaitForSearch("r2")
	if outcome.Status != "delivered" {
		t.Fatalf("expected delivery, got %s (%+v)", outcome.Status, outcome.Event)
	}
	if outcome.Result == nil || len(outcome.Result.Hits) == 0 {
		t.Fatal("delivered search should contain hits for 'epoch'")
	}
}

func TestLateResultBlockedByEpochBoundary(t *testing.T) {
	manager := testManager(t)
	session, _ := manager.CreateSession("s1", "alpha", "beta")

	if _, err := session.StartSearch("r3", model.Left, "scroll", 250*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	// A new search starts a new epoch and cancels the previous request.
	if _, err := session.StartSearch("r4", model.Left, "table", 30*time.Millisecond); err != nil {
		t.Fatal(err)
	}

	first := session.WaitForSearch("r3")
	if first.Status != "late" {
		t.Fatalf("r3 should be classified late, got %s", first.Status)
	}
	if first.Boundary.StaleEpoch >= first.Boundary.CurrentEpoch {
		t.Fatalf("boundary epochs wrong: %+v", first.Boundary)
	}

	second := session.WaitForSearch("r4")
	if second.Status != "delivered" {
		t.Fatalf("r4 should be delivered, got %s", second.Status)
	}
}

func TestCollapseRebuildsAndJumpFallsBack(t *testing.T) {
	manager := testManager(t)
	session, _ := manager.CreateSession("s1", "alpha", "beta")

	if _, err := session.SetCollapsed(model.Right, "beta-c1", true); err != nil {
		t.Fatal(err)
	}
	position := session.ResolveJump(model.Left, "alpha-c1-p1")
	if !position.Fallback {
		t.Fatal("jump into a collapsed counterpart must fall back")
	}
	visible := map[string]bool{}
	for _, anchor := range session.Snapshot().Table.RightAnchors {
		visible[anchor.BlockID] = true
	}
	if !visible[position.BlockID] {
		t.Fatalf("fallback position %s is not visible", position.BlockID)
	}
}

func TestFootnoteResolution(t *testing.T) {
	manager := testManager(t)
	session, _ := manager.CreateSession("s1", "alpha", "beta")

	position, err := session.ResolveFootnote(model.Left, "alpha-c1-n1")
	if err != nil {
		t.Fatal(err)
	}
	if position.BlockID == "" {
		t.Fatal("footnote must resolve to a visible block")
	}

	if _, err := session.ResolveFootnote(model.Left, "alpha-c1-p1"); err == nil {
		t.Fatal("non-footnote block should be rejected")
	}
}

func TestConcurrentSessionsAreIsolated(t *testing.T) {
	manager := testManager(t)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := "session-" + string(rune('a'+i))
			session, err := manager.CreateSession(id, "alpha", "beta")
			if err != nil {
				t.Error(err)
				return
			}
			if _, err := session.SetStrategy(model.StrategyParagraph); err != nil {
				t.Error(err)
			}
			session.SetPaused(i%2 == 0)
			if _, err := session.StartSearch("r-"+id, model.Left, "the", 20*time.Millisecond); err != nil {
				t.Error(err)
			}
			outcome := session.WaitForSearch("r-" + id)
			if outcome.Status != "delivered" {
				t.Errorf("session %s lost its search result: %s", id, outcome.Status)
			}
		}(i)
	}
	wg.Wait()
}

func TestTraceExposesCancellationTrackAndReasons(t *testing.T) {
	manager := testManager(t)
	session, _ := manager.CreateSession("s1", "alpha", "beta")

	_, _ = session.StartSearch("r5", model.Left, "mapping", 300*time.Millisecond)
	_, _ = session.SetStrategy(model.StrategyParagraph)
	outcome := session.WaitForSearch("r5")
	if outcome.Status != "late" {
		t.Fatalf("expected canceled search, got %s", outcome.Status)
	}

	traces := session.trace.list()
	reasons := map[string]bool{}
	types := map[string]bool{}
	for _, event := range traces {
		reasons[event.Reason] = true
		types[event.Type] = true
	}
	if !types[EventSearchCanceled] || !reasons[SkipRequestCanceled] {
		t.Fatalf("cancellation track missing: types=%v reasons=%v", types, reasons)
	}
}
