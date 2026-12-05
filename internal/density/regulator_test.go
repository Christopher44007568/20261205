package density

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func testClock() Clock {
	t0 := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	n := 0
	return func() time.Time {
		n++
		return t0.Add(time.Duration(n) * time.Millisecond)
	}
}

func newTestRegulator(t *testing.T) *Regulator {
	t.Helper()
	r, err := NewRegulator(t.TempDir(), testClock())
	if err != nil {
		t.Fatalf("NewRegulator: %v", err)
	}
	return r
}

func validCustom() *Tokens {
	return &Tokens{RowHeight: 42, Spacing: 10, IconSize: 17, FontSize: 13.5}
}

func TestDefaultStateIsStandard(t *testing.T) {
	r := newTestRegulator(t)
	st := r.State()
	if st.Active != "standard" || st.Preset != PresetStandard || st.Source != SourcePreset {
		t.Fatalf("unexpected default state: %+v", st)
	}
	if st.Tokens.RowHeight != 48 || st.Tokens.HitTarget != 44 {
		t.Fatalf("standard tokens wrong: %+v", st.Tokens)
	}
	for _, id := range PresetOrder {
		p := Presets[id]
		if p.Tokens.HitTarget != HitTargetMin {
			t.Fatalf("preset %s hit target below floor", id)
		}
	}
	if Presets[PresetRelaxed].Tokens.RowHeight <= Presets[PresetStandard].Tokens.RowHeight ||
		Presets[PresetStandard].Tokens.RowHeight <= Presets[PresetCompact].Tokens.RowHeight {
		t.Fatalf("row heights must order relaxed > standard > compact")
	}
}

func TestPresetSwitchAppliesContract(t *testing.T) {
	r := newTestRegulator(t)
	out, err := r.Submit(&SubmitRequest{Kind: KindPreset, Preset: PresetCompact, ClientID: "p1"})
	if err != nil {
		t.Fatalf("submit compact: %v", err)
	}
	if out.Change.Status != StatusApplied || out.Queued {
		t.Fatalf("expected applied, got %+v", out.Change)
	}
	if out.State.Revision != 1 || out.State.Active != "compact" {
		t.Fatalf("unexpected state: %+v", out.State)
	}
	if out.Change.Revision != 1 || out.Change.ID == "" {
		t.Fatalf("change missing revision/id: %+v", out.Change)
	}
	if out.Change.ResultState == nil || out.Change.ResultState.Tokens.IconSize != 16 {
		t.Fatalf("result snapshot missing tokens: %+v", out.Change.ResultState)
	}
}

func TestCustomRecordSeparateAndResetIsolation(t *testing.T) {
	r := newTestRegulator(t)

	customOut, err := r.Submit(&SubmitRequest{Kind: KindCustom, Tokens: validCustom(), Origin: "slider"})
	if err != nil {
		t.Fatalf("custom submit: %v", err)
	}
	if customOut.State.Source != SourceCustom || customOut.State.Custom == nil {
		t.Fatalf("custom source not recorded: %+v", customOut.State)
	}
	if customOut.State.Custom.Origin != "slider" || customOut.State.Custom.Revision != 1 {
		t.Fatalf("custom record wrong: %+v", customOut.State.Custom)
	}
	// Preset record remains standard while custom is active.
	if customOut.State.Preset != PresetStandard {
		t.Fatalf("preset record mutated by custom write: %s", customOut.State.Preset)
	}

	// Reset the preset source only: custom record must survive.
	resetPreset, err := r.Submit(&SubmitRequest{Kind: KindReset, ResetSource: SourcePreset})
	if err != nil {
		t.Fatalf("reset preset: %v", err)
	}
	if resetPreset.State.Active != "standard" || resetPreset.State.Source != SourcePreset {
		t.Fatalf("preset reset did not restore standard: %+v", resetPreset.State)
	}
	if resetPreset.State.Custom == nil || resetPreset.State.Custom.Tokens.RowHeight != 42 {
		t.Fatalf("custom record was wrongly cleared by preset reset: %+v", resetPreset.State.Custom)
	}

	// Switch back to custom, then reset custom source only: preset record
	// must remain the factory standard and custom must be gone.
	if _, err := r.Submit(&SubmitRequest{Kind: KindCustom, Tokens: validCustom()}); err != nil {
		t.Fatalf("re-apply custom: %v", err)
	}
	resetCustom, err := r.Submit(&SubmitRequest{Kind: KindReset, ResetSource: SourceCustom})
	if err != nil {
		t.Fatalf("reset custom: %v", err)
	}
	if resetCustom.State.Custom != nil {
		t.Fatalf("custom record not cleared: %+v", resetCustom.State.Custom)
	}
	if resetCustom.State.Active != "standard" || resetCustom.State.Preset != PresetStandard {
		t.Fatalf("fallback preset wrong after custom reset: %+v", resetCustom.State)
	}
}

func TestInvalidCustomTokensRejected(t *testing.T) {
	r := newTestRegulator(t)
	bad := validCustom()
	bad.RowHeight = 10
	if _, err := r.Submit(&SubmitRequest{Kind: KindCustom, Tokens: bad}); !errors.Is(err, ErrInvalidCustomSize) {
		t.Fatalf("expected ErrInvalidCustomSize, got %v", err)
	}
	bad2 := validCustom()
	bad2.FontSize = 99
	if _, err := r.Submit(&SubmitRequest{Kind: KindCustom, Tokens: bad2}); !errors.Is(err, ErrInvalidCustomSize) {
		t.Fatalf("expected font range error, got %v", err)
	}
	if r.State().Revision != 0 {
		t.Fatalf("rejected request must not bump revision")
	}
}

func TestConcurrentModificationsSerialized(t *testing.T) {
	r := newTestRegulator(t)
	const n = 50
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			var req *SubmitRequest
			if i%2 == 0 {
				req = &SubmitRequest{Kind: KindPreset, Preset: PresetOrder[i%3]}
			} else {
				tok := validCustom()
				tok.RowHeight = 38 + (i % 20)
				req = &SubmitRequest{Kind: KindCustom, Tokens: tok}
			}
			out, err := r.Submit(req)
			if err != nil {
				errs <- err
				return
			}
			if out.Change.Status != StatusApplied {
				errs <- errors.New("change not applied")
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent submit error: %v", err)
	}
	st := r.State()
	if st.Revision != n || st.Seq != n {
		t.Fatalf("expected revision/seq %d, got rev=%d seq=%d", n, st.Revision, st.Seq)
	}
	changes := r.Changes()
	if len(changes) != n {
		t.Fatalf("audit log length %d, want %d", len(changes), n)
	}
	seenIDs := map[string]bool{}
	seenSeqs := map[int64]bool{}
	for _, ch := range changes {
		if seenIDs[ch.ID] {
			t.Fatalf("duplicate change id %s", ch.ID)
		}
		if seenSeqs[ch.Seq] {
			t.Fatalf("duplicate seq %d", ch.Seq)
		}
		seenIDs[ch.ID] = true
		seenSeqs[ch.Seq] = true
	}
}

func TestMissingDependencyEnqueuesPendingThenRetryApplies(t *testing.T) {
	r := newTestRegulator(t)
	r.SetDependency("custom-store", false)

	out, err := r.Submit(&SubmitRequest{Kind: KindCustom, Tokens: validCustom()})
	if err != nil {
		t.Fatalf("submit with missing dep should queue, not error: %v", err)
	}
	if !out.Queued || out.Change.Status != StatusPending {
		t.Fatalf("expected queued pending outcome, got %+v", out.Change)
	}
	if out.Change.QueueState != QueueStateQueued || !out.Change.Retryable {
		t.Fatalf("queue contract fields wrong: %+v", out.Change)
	}
	if len(out.Change.MissingDeps) != 1 || out.Change.MissingDeps[0] != "custom-store" {
		t.Fatalf("missing deps wrong: %v", out.Change.MissingDeps)
	}
	if r.State().Revision != 0 {
		t.Fatalf("queued change must not bump revision")
	}
	q := r.Queue()
	if len(q) != 1 || q[0].ID != out.Change.ID {
		t.Fatalf("queue mismatch: %+v", q)
	}

	// Retry while dependency still missing stays pending.
	retryOut, err := r.Retry(out.Change.ID)
	if err != nil {
		t.Fatalf("retry while blocked: %v", err)
	}
	if !retryOut.Queued || retryOut.Change.Attempts != 1 {
		t.Fatalf("retry should remain queued with attempts=1: %+v", retryOut.Change)
	}

	// Dependency recovered: local retry applies the pending adjustment.
	r.SetDependency("custom-store", true)
	retryOut, err = r.Retry(out.Change.ID)
	if err != nil {
		t.Fatalf("retry after dependency ready: %v", err)
	}
	if retryOut.Change.Status != StatusApplied || retryOut.Change.Revision != 1 {
		t.Fatalf("retry did not apply: %+v", retryOut.Change)
	}
	if r.State().Custom == nil || r.State().Tokens.RowHeight != 42 {
		t.Fatalf("state not updated after retry: %+v", r.State())
	}
	if len(r.Queue()) != 0 {
		t.Fatalf("queue should be empty after apply")
	}
}

func TestDrainProcessesReadyEntriesInOrder(t *testing.T) {
	r := newTestRegulator(t)
	r.SetDependency("dep-a", false)
	r.SetDependency("dep-b", false)

	first, _ := r.Submit(&SubmitRequest{Kind: KindApply, Preset: PresetCompact, Requires: []string{"dep-a"}})
	second, _ := r.Submit(&SubmitRequest{Kind: KindCustom, Tokens: validCustom(), Requires: []string{"dep-b"}})
	if !first.Queued || !second.Queued {
		t.Fatalf("both should be queued")
	}

	// Only dep-a recovers: drain applies the older first entry; the newer
	// entry still waits on dep-b.
	r.SetDependency("dep-a", true)
	rep := r.Drain()
	if len(rep.Applied) != 1 || rep.Applied[0].ID != first.Change.ID {
		t.Fatalf("drain should apply only first: %+v", rep)
	}
	if len(rep.Pending) != 1 || rep.Pending[0].ID != second.Change.ID {
		t.Fatalf("second should remain pending: %+v", rep.Pending)
	}
	if r.State().Active != "compact" {
		t.Fatalf("first change effects missing")
	}

	r.SetDependency("dep-b", true)
	rep = r.Drain()
	if len(rep.Applied) != 1 || rep.Applied[0].ID != second.Change.ID {
		t.Fatalf("second drain should apply second: %+v", rep.Applied)
	}
	if len(rep.Pending) != 0 {
		t.Fatalf("queue should drain empty")
	}
	if r.State().Custom == nil {
		t.Fatalf("custom effect missing after drain")
	}
}

func TestRecoverBlocksRestoreOfOldVersionWithNewerPending(t *testing.T) {
	r := NewRegulatorMemory(t)

	first, err := r.Submit(&SubmitRequest{Kind: KindPreset, Preset: PresetRelaxed})
	if err != nil {
		t.Fatal(err)
	}
	if first.State.Revision != 1 {
		t.Fatalf("setup revision = %d", first.State.Revision)
	}

	r.SetDependency("future-dep", false)
	blocker, err := r.Submit(&SubmitRequest{
		Kind: KindCustom, Tokens: validCustom(), Requires: []string{"future-dep"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !blocker.Queued {
		t.Fatalf("blocker should be pending")
	}

	report, err := r.Recover(RecoverOptions{RestoreRevision: 1, DrainFirst: true})
	if !errors.Is(err, ErrNewerUnprocessed) {
		t.Fatalf("expected ErrNewerUnprocessed, got %v", err)
	}
	if report == nil || !report.Blocked || report.Code != "newer_changes_unprocessed" {
		t.Fatalf("block report wrong: %+v", report)
	}
	if len(report.BlockedBy) != 1 || report.BlockedBy[0] != blocker.Change.ID {
		t.Fatalf("blockedBy should name newer pending change: %+v", report.BlockedBy)
	}
	if report.NewestUnprocessedSeq != blocker.Change.Seq {
		t.Fatalf("newest unprocessed seq wrong: %d", report.NewestUnprocessedSeq)
	}
	// State must not be rolled back while the newer modification is unprocessed.
	if r.State().Active != "relaxed" || r.State().Revision != 1 {
		t.Fatalf("state mutated by blocked recovery: %+v", r.State())
	}
	if len(r.Queue()) != 1 {
		t.Fatalf("pending entry must remain in queue")
	}

	// Once the newer modification is processed, restoring the old snapshot
	// is allowed and recorded as a new revision (history not rewritten).
	r.SetDependency("future-dep", true)
	report, err = r.Recover(RecoverOptions{RestoreRevision: 1, DrainFirst: true})
	if err != nil {
		t.Fatalf("recovery after queue cleared: %v", err)
	}
	if !report.Restored || report.NewRevision != 3 || report.RestoreChangeID == "" {
		t.Fatalf("restore should create revision 3: %+v", report)
	}
	st := r.State()
	if st.Active != "relaxed" || st.Tokens.RowHeight != Presets[PresetRelaxed].Tokens.RowHeight {
		t.Fatalf("restored tokens wrong: %+v", st)
	}
	changes := r.Changes()
	last := changes[len(changes)-1]
	if last.Kind != KindRestore || last.Status != StatusApplied {
		t.Fatalf("restore must be an audited applied change: %+v", last)
	}
}

func TestRecoverUnknownRevisionNotFound(t *testing.T) {
	r := NewRegulatorMemory(t)
	_, err := r.Recover(RecoverOptions{RestoreRevision: 99})
	var nf ErrNotFound
	if !errors.As(err, &nf) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestBaseRevisionConflict(t *testing.T) {
	r := newTestRegulator(t)
	if _, err := r.Submit(&SubmitRequest{Kind: KindPreset, Preset: PresetCompact}); err != nil {
		t.Fatal(err)
	}
	_, err := r.Submit(&SubmitRequest{Kind: KindPreset, Preset: PresetRelaxed, BaseRevision: 99})
	var conflict *ConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("expected ConflictError, got %v", err)
	}
	if conflict.Current != 1 || conflict.Base != 99 {
		t.Fatalf("conflict fields wrong: %+v", conflict)
	}
	if r.State().Active != "compact" {
		t.Fatalf("conflicting submit must not apply")
	}
}

func TestClientIDIdempotentRetry(t *testing.T) {
	r := newTestRegulator(t)
	r.SetDependency("custom-store", false)
	req := &SubmitRequest{Kind: KindCustom, Tokens: validCustom(), ClientID: "same-client"}
	first, err := r.Submit(req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := r.Submit(req)
	if err != nil {
		t.Fatal(err)
	}
	if !second.Replayed || second.Change.ID != first.Change.ID {
		t.Fatalf("same clientId must replay original: first=%s second=%+v", first.Change.ID, second.Change)
	}
	if len(r.Changes()) != 1 {
		t.Fatalf("idempotent retry must not create a second change")
	}
}

func TestPersistenceReloadKeepsPendingQueue(t *testing.T) {
	dir := t.TempDir()
	r1, err := NewRegulator(dir, testClock())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r1.Submit(&SubmitRequest{Kind: KindPreset, Preset: PresetCompact}); err != nil {
		t.Fatal(err)
	}
	r1.SetDependency("custom-store", false)
	out, err := r1.Submit(&SubmitRequest{Kind: KindCustom, Tokens: validCustom()})
	if err != nil {
		t.Fatal(err)
	}

	r2, err := NewRegulator(dir, testClock())
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if r2.State().Revision != 1 {
		t.Fatalf("applied revision not persisted: %d", r2.State().Revision)
	}
	q := r2.Queue()
	if len(q) != 1 || q[0].ID != out.Change.ID || q[0].Status != StatusPending {
		t.Fatalf("pending queue not restored: %+v", q)
	}
	if len(r2.Changes()) != 2 {
		t.Fatalf("audit log not restored: %d", len(r2.Changes()))
	}
	// Recovery on the reloaded regulator still enforces the ordering rule.
	_, err = r2.Recover(RecoverOptions{RestoreRevision: 1, DrainFirst: true})
	if !errors.Is(err, ErrNewerUnprocessed) {
		t.Fatalf("reloaded recovery should still block: %v", err)
	}
}

// NewRegulatorMemory is a test helper for the no-persistence path.
func NewRegulatorMemory(t *testing.T) *Regulator {
	t.Helper()
	r, err := NewRegulator("", testClock())
	if err != nil {
		t.Fatalf("NewRegulator memory: %v", err)
	}
	return r
}
