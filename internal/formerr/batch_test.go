package formerr_test

import (
	"errors"
	"testing"

	"formerr/internal/formerr"
	"formerr/internal/i18n"
)

// scriptedWorker counts executions per record id and fails a configured id on
// its first attempt (simulating a transient exception branch).
type scriptedWorker struct {
	calls        map[string]int
	failFirstTry map[string]bool
	alwaysFail   map[string]bool
}

func (w *scriptedWorker) Process(record formerr.BatchRecord) (*formerr.ItemOutput, error) {
	w.calls[record.ID]++
	attempt := w.calls[record.ID]
	if w.alwaysFail[record.ID] {
		return nil, errors.New("permanent failure for " + record.ID)
	}
	if w.failFirstTry[record.ID] && attempt == 1 {
		return nil, errors.New("transient failure for " + record.ID)
	}
	return &formerr.ItemOutput{ID: record.ID, Locale: record.Locale}, nil
}

func batchRecords() []formerr.BatchRecord {
	return []formerr.BatchRecord{
		{ID: "b1", Locale: "zh-CN", Error: formerr.ErrorRecord{Field: "email", Code: "validation.email"}},
		{ID: "b2", Locale: "en-US", Error: formerr.ErrorRecord{Field: "name", Code: "validation.required"}},
		{ID: "b3", Locale: "ja-JP", Error: formerr.ErrorRecord{Field: "age", Code: "validation.number"}},
		{ID: "b4", Locale: "zh-CN", Error: formerr.ErrorRecord{Field: "phone", Code: "unknown.code.x", Params: i18n.Params{"k": "v"}}},
	}
}

// TestBatch_PreservesSuccessAndFailureSeparately runs a mixed batch and asserts
// the report partitions every record into exactly one bucket.
func TestBatch_PreservesSuccessAndFailureSeparately(t *testing.T) {
	worker := &scriptedWorker{
		calls:        map[string]int{},
		failFirstTry: map[string]bool{"b2": true},
		alwaysFail:   map[string]bool{"b3": true},
	}
	processor := formerr.NewBatchProcessor(formerr.NewPresenter(), formerr.NewLedger()).
		WithWorker(worker.Process)

	report := processor.Process(batchRecords())
	succeeded, failed := report.PartitionIDs()

	if report.Total != 4 {
		t.Fatalf("total = %d", report.Total)
	}
	if !sameIDs(succeeded, []string{"b1", "b4"}) {
		t.Errorf("succeeded = %v, want [b1 b4]", succeeded)
	}
	if !sameIDs(failed, []string{"b2", "b3"}) {
		t.Errorf("failed = %v, want [b2 b3]", failed)
	}
	if len(report.Succeeded)+len(report.Failed) != report.Total {
		t.Fatal("success/failure slices do not partition the batch")
	}
	for _, item := range report.Failed {
		if item.OK || item.Err == "" {
			t.Errorf("failed item %+v should carry an error", item)
		}
	}
	// b4 uses an unknown code; with the scripted worker it is still a success.
	// The unknown-code fallback rendering itself is asserted in presenter tests
	// and in TestBatchDefaultWorkerUnknownCode below.
	var b4 *formerr.ItemResult
	for i := range report.Succeeded {
		if report.Succeeded[i].ID == "b4" {
			b4 = &report.Succeeded[i]
		}
	}
	if b4 == nil || !b4.OK || b4.Output == nil {
		t.Fatalf("b4 should succeed with output: %+v", report.Succeeded)
	}
}

// TestBatchDefaultWorkerUnknownCodeSucceeds verifies the production worker
// renders unknown codes through the diagnostic fallback instead of failing.
func TestBatchDefaultWorkerUnknownCodeSucceeds(t *testing.T) {
	processor := formerr.NewBatchProcessor(formerr.NewPresenter(), formerr.NewLedger())
	report := processor.Process([]formerr.BatchRecord{{
		ID:     "unk",
		Locale: "ja-JP",
		Error:  formerr.ErrorRecord{Field: "phone", Code: "x.y.z", Params: i18n.Params{"n": 1}},
	}})
	if len(report.Succeeded) != 1 || len(report.Failed) != 0 {
		t.Fatalf("report = %+v", report)
	}
	output := report.Succeeded[0].Output
	if output.Presentation == nil || len(output.Presentation.Diagnostics) != 1 {
		t.Fatalf("expected diagnostic fallback output: %+v", output)
	}
	if output.View == nil || !output.View.Unknown {
		t.Fatalf("expected unknown view flag: %+v", output.View)
	}
}

// TestBatch_RetryDoesNotDuplicateExecutions verifies that re-running the same
// batch replays successful items without invoking the worker again, while
// failed items are retried.
func TestBatch_RetryDoesNotDuplicateExecutions(t *testing.T) {
	worker := &scriptedWorker{
		calls:        map[string]int{},
		failFirstTry: map[string]bool{"b2": true},
		alwaysFail:   map[string]bool{"b3": true},
	}
	ledger := formerr.NewLedger()
	processor := formerr.NewBatchProcessor(formerr.NewPresenter(), ledger).WithWorker(worker.Process)
	records := batchRecords()

	first := processor.Process(records)
	if _, failed := first.PartitionIDs(); !sameIDs(failed, []string{"b2", "b3"}) {
		t.Fatalf("first run failed = %v", failed)
	}

	// Retry the whole batch with the same records.
	second := processor.Process(records)
	succeeded, failed := second.PartitionIDs()

	// b1/b4 are ledger replays (no worker call); b2 recovered on retry; b3 still fails.
	if !sameIDs(succeeded, []string{"b1", "b4", "b2"}) {
		t.Errorf("second run succeeded = %v, want [b1 b4 b2]", succeeded)
	}
	if !sameIDs(failed, []string{"b3"}) {
		t.Errorf("second run failed = %v, want [b3]", failed)
	}
	replayed := map[string]bool{}
	for _, item := range second.Succeeded {
		if item.ID == "b1" || item.ID == "b4" {
			if !item.Replayed {
				t.Errorf("%s should be marked replayed", item.ID)
			}
			replayed[item.ID] = true
		}
	}
	if !replayed["b1"] || !replayed["b4"] {
		t.Errorf("expected b1/b4 replays, got %v", replayed)
	}

	// Execution counts are the decisive no-duplicate assertion.
	for _, id := range []string{"b1", "b4"} {
		if got := ledger.ExecutionCount(id); got != 1 {
			t.Errorf("successful %s executed %d times, want exactly 1", id, got)
		}
		if worker.calls[id] != 1 {
			t.Errorf("worker called for %s %d times, want 1", id, worker.calls[id])
		}
	}
	if got := worker.calls["b2"]; got != 2 {
		t.Errorf("flaky b2 worker calls = %d, want 2 (initial + retry)", got)
	}
	if got := worker.calls["b3"]; got != 2 {
		t.Errorf("always-fail b3 worker calls = %d, want 2", got)
	}

	// RetryFailed targets only the remaining failure and does not touch successes.
	retry := processor.RetryFailed(records)
	if len(retry.Failed) != 1 || retry.Failed[0].ID != "b3" {
		t.Errorf("RetryFailed should only retry b3: %+v", retry)
	}
	if got := ledger.ExecutionCount("b1"); got != 1 {
		t.Errorf("RetryFailed re-executed success b1: count=%d", got)
	}
	if got := worker.calls["b3"]; got != 3 {
		t.Errorf("b3 calls after RetryFailed = %d, want 3", worker.calls["b3"])
	}

	// Another full re-run replays all three successes and only executes b3.
	third := processor.Process(records)
	if len(third.Failed) != 1 || third.Failed[0].ID != "b3" {
		t.Errorf("third run failed = %+v", third.Failed)
	}
	for _, id := range []string{"b1", "b2", "b4"} {
		if got := worker.calls[id]; got != expectedCalls(id) {
			t.Errorf("%s worker calls = %d, want %d (no duplicate success execution)", id, got, expectedCalls(id))
		}
	}
}

func expectedCalls(id string) int {
	if id == "b2" {
		return 2 // failed once, succeeded on second attempt; never re-run after success
	}
	return 1
}

// TestBatchDefaultWorkerValidation verifies the production worker separates
// invalid records (failures) from renderable ones (successes).
func TestBatchDefaultWorkerValidation(t *testing.T) {
	processor := formerr.NewBatchProcessor(formerr.NewPresenter(), formerr.NewLedger())
	records := []formerr.BatchRecord{
		{ID: "ok", Locale: "en-US", Error: formerr.ErrorRecord{Field: "email", Code: "validation.email"}},
		{ID: "no-field", Error: formerr.ErrorRecord{Code: "validation.required"}},
		{ID: "no-code", Error: formerr.ErrorRecord{Field: "name"}},
		{Error: formerr.ErrorRecord{Field: "name", Code: "validation.required"}}, // missing ID
	}
	report := processor.Process(records)
	succeeded, failed := report.PartitionIDs()
	if !sameIDs(succeeded, []string{"ok"}) {
		t.Errorf("succeeded = %v", succeeded)
	}
	if !sameIDs(failed, []string{"no-field", "no-code", ""}) {
		t.Errorf("failed = %v", failed)
	}
}

func sameIDs(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	seen := make(map[string]int)
	for _, id := range got {
		seen[id]++
	}
	for _, id := range want {
		seen[id]--
		if seen[id] < 0 {
			return false
		}
	}
	return true
}
