package migration

import (
	"testing"
)

func overrideSet() []Override {
	return []Override{
		{Kind: KindLocale, ID: "loc-sr-cs", New: "sr-Latn-RS"},
		{Kind: KindRegion, ID: "reg-su", New: "RU"},
		{Kind: KindRegion, ID: "reg-yu", New: "RS"},
		{Kind: KindResource, ID: "res-sr-cs", New: "bundle_sr-Latn-RS.po"},
		{Kind: KindResource, ID: "res-legacy-xx", New: "messages_und.properties"},
		{Kind: KindPreference, ID: "pref-report-region", New: "RU"},
	}
}

func TestBuildPlanListsUnmigratableBeforeExecution(t *testing.T) {
	eng := NewEngine()
	plan := eng.Plan(nil)
	if plan.Ready {
		t.Fatal("seed plan should not be ready")
	}
	if len(plan.Unresolved) != 6 {
		t.Fatalf("unresolved = %d, want 6", len(plan.Unresolved))
	}
	if plan.Counts.Total != 24 || plan.Counts.Auto != 18 || plan.Counts.Manual != 6 {
		t.Fatalf("counts = %+v", plan.Counts)
	}
	for _, item := range plan.Unresolved {
		if item.Reason == "" {
			t.Fatalf("unresolved item %s has no reason", item.ID)
		}
	}

	ready := eng.Plan(overrideSet())
	if !ready.Ready || len(ready.Unresolved) != 0 || len(ready.Issues) != 0 {
		t.Fatalf("overridden plan should be ready: %+v", ready)
	}
}

func TestExecuteRollsBackThenRetriesAtomically(t *testing.T) {
	eng := NewEngine()
	res, apiErr := eng.Execute(ExecuteRequest{BaseRevision: 0, Attempt: 1})
	if apiErr == nil || apiErr.Code != "unresolved_items" {
		t.Fatalf("execute without overrides should be blocked, got %+v %+v", res, apiErr)
	}
	if st := eng.State(); st.Phase != PhaseLegacy || st.Revision != 0 {
		t.Fatalf("blocked execution changed state: %+v", st)
	}

	res, apiErr = eng.Execute(ExecuteRequest{
		RunID: "first", BaseRevision: 0, Attempt: 1,
		Overrides: overrideSet(), InjectFailure: true,
	})
	if apiErr != nil {
		t.Fatalf("first execute returned API error: %+v", apiErr)
	}
	if res.Committed || !res.RolledBack || len(res.FailedItems) != 2 {
		t.Fatalf("first execute should roll back with 2 failures: %+v", res)
	}
	st := eng.State()
	if st.Phase != PhaseLegacy || st.Revision != 0 || st.Confirmed {
		t.Fatalf("rollback left mixed state: %+v", st)
	}
	if item := findItem(st.Categories, KindResource, "res-in"); item == nil || item.Target != "resources_id.json" {
		t.Fatalf("resource target changed after rollback: %+v", item)
	}

	res, apiErr = eng.Execute(ExecuteRequest{
		RunID: "retry", BaseRevision: 0, Attempt: 2,
		Overrides: overrideSet(), InjectFailure: true,
	})
	if apiErr != nil || !res.Committed || res.Revision != 1 || len(res.Migrated) != 24 {
		t.Fatalf("retry should commit all 24 items: %+v %+v", res, apiErr)
	}
	st = eng.State()
	if st.Phase != PhaseMigrated || st.Revision != 1 || st.Confirmed {
		t.Fatalf("committed state = %+v", st)
	}
	if !allResolved(st.Categories) {
		t.Fatal("committed snapshot still has unresolved items")
	}
}

func TestConfirmCannotBeOverwrittenByLateRun(t *testing.T) {
	eng := NewEngine()
	if _, apiErr := eng.Execute(ExecuteRequest{
		RunID: "run-a", BaseRevision: 0, Attempt: 1, Overrides: overrideSet(),
	}); apiErr != nil {
		t.Fatalf("execute: %+v", apiErr)
	}
	conf, apiErr := eng.Confirm(ConfirmRequest{RunID: "run-a", Revision: 1})
	if apiErr != nil || !conf.Confirmed || conf.ConfirmedRunID != "run-a" {
		t.Fatalf("confirm: %+v %+v", conf, apiErr)
	}
	conf, apiErr = eng.Confirm(ConfirmRequest{RunID: "run-a", Revision: 1})
	if apiErr != nil || !conf.Confirmed {
		t.Fatalf("idempotent confirm failed: %+v %+v", conf, apiErr)
	}
	_, apiErr = eng.Confirm(ConfirmRequest{RunID: "run-late", Revision: 1})
	if apiErr == nil || apiErr.Code != "confirmation_locked" {
		t.Fatalf("late confirm must be locked, got %+v", apiErr)
	}
	if st := eng.State(); st.ConfirmedRunID != "run-a" {
		t.Fatalf("confirmation overwritten: %+v", st)
	}
}

func TestCancelLeavesOriginalResourcesAndPreferences(t *testing.T) {
	eng := NewEngine()
	before := eng.State()
	cancel, apiErr := eng.Cancel("cancel-1")
	if apiErr != nil || !cancel.Canceled || cancel.Revision != 0 {
		t.Fatalf("cancel: %+v %+v", cancel, apiErr)
	}
	after := eng.State()
	if after.Revision != before.Revision || after.Phase != before.Phase || after.Confirmed {
		t.Fatalf("cancel changed snapshot: before=%+v after=%+v", before, after)
	}
	for _, cat := range before.Categories {
		for _, item := range cat.Items {
			got := findItem(after.Categories, item.Kind, item.ID)
			if got == nil || got.Old != item.Old || got.Target != item.Target {
				t.Fatalf("cancel changed %s/%s: %+v", item.Kind, item.ID, got)
			}
		}
	}
}

func TestLegacyEntryGuardAfterMigration(t *testing.T) {
	eng := NewEngine()
	entry, apiErr := eng.LegacyEntry("language-settings", false)
	if apiErr != nil || entry.Blocked || entry.OldLocale != "iw" {
		t.Fatalf("legacy entry before migration: %+v %+v", entry, apiErr)
	}
	if _, apiErr := eng.Execute(ExecuteRequest{
		RunID: "run-a", BaseRevision: 0, Attempt: 1, Overrides: overrideSet(),
	}); apiErr != nil {
		t.Fatalf("execute: %+v", apiErr)
	}
	entry, apiErr = eng.LegacyEntry("language-settings", false)
	if apiErr != nil || !entry.Blocked || entry.OldLocale != "" || entry.OldRegion != "" {
		t.Fatalf("migrated legacy entry leaked old data: %+v %+v", entry, apiErr)
	}
	_, apiErr = eng.LegacyEntry("language-settings", true)
	if apiErr == nil || apiErr.Code != "migration_required" {
		t.Fatalf("legacy write should be blocked: %+v", apiErr)
	}
}

func TestSampleIsDeterministicAndRetryable(t *testing.T) {
	eng := NewEngine()
	a := eng.Sample(1, "fault-once")
	b := eng.Sample(1, "fault-once")
	if a.Signature != b.Signature {
		t.Fatalf("sample signature changed: %s vs %s", a.Signature, b.Signature)
	}
	if len(a.FailureIDs) != 2 || len(a.ManualIDs) != 6 {
		t.Fatalf("sample values = %+v", a)
	}
	retry := eng.Sample(2, "fault-once")
	if len(retry.FailureIDs) != 0 {
		t.Fatalf("retry sample should have no failures: %+v", retry)
	}
}

func allResolved(categories []Category) bool {
	for _, cat := range categories {
		for _, item := range cat.Items {
			if !item.Resolved || item.Target == "" || item.Issue != "" {
				return false
			}
		}
	}
	return true
}
