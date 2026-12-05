package inherit

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSampleScenarioContracts(t *testing.T) {
	t.Run("all-agree", func(t *testing.T) {
		report, apiErr := BuildSampleReport("all-agree", SampleOptions{})
		if apiErr != nil {
			t.Fatalf("unexpected error: %v", apiErr)
		}
		if report.Final.Code != "zh-CN" || !report.Final.CanWriteBack {
			t.Fatalf("unexpected final: %+v", report.Final)
		}
		if len(report.Conflicts) != 0 {
			t.Fatalf("expected no conflicts, got %d", len(report.Conflicts))
		}
		for _, src := range report.Sources {
			if !src.Included || src.Status != StatusActive {
				t.Fatalf("source %s not active/included: %+v", src.Source, src)
			}
		}
	})

	t.Run("variant-conflict pending then resolved", func(t *testing.T) {
		report, _ := BuildSampleReport("variant-conflict", SampleOptions{})
		if len(report.Conflicts) != 2 {
			t.Fatalf("expected 2 conflict fields, got %d", len(report.Conflicts))
		}
		locale := report.Conflicts[0]
		if locale.Field != "locale" || locale.Kind != IssueVariant || locale.Status != ConflictPending {
			t.Fatalf("bad locale conflict: %+v", locale)
		}
		if report.Final.CanWriteBack || report.Final.Code != "" {
			t.Fatalf("pending conflicts must block final: %+v", report.Final)
		}
		resolved, apiErr := BuildSampleReport("variant-conflict", SampleOptions{
			Resolutions: map[string]Resolution{
				"cf-locale-zh":   {ItemKey: "cf-locale-zh", Field: "locale", Value: "zh-TW"},
				"cf-fallback-en": {ItemKey: "cf-fallback-en", Field: "fallback", Value: "en-GB"},
			},
		})
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		if resolved.Final.Code != "zh-TW" || resolved.Final.Basis != "user_confirmation" || !resolved.Final.CanWriteBack {
			t.Fatalf("resolution not applied: %+v", resolved.Final)
		}
	})

	t.Run("invalid and expired excluded", func(t *testing.T) {
		invalid, _ := BuildSampleReport("invalid-code", SampleOptions{})
		device := invalid.Sources[1]
		if device.Source != SourceDeviceRegion || device.Valid || device.Included {
			t.Fatalf("device invalid source should be excluded: %+v", device)
		}
		if invalid.Final.Code != "zh-CN" {
			t.Fatalf("invalid item must not block agreement, got %s", invalid.Final.Code)
		}
		expired, _ := BuildSampleReport("expired-setting", SampleOptions{})
		session := expired.Sources[0]
		if session.Status != StatusExpired || session.Included {
			t.Fatalf("expired session should be excluded: %+v", session)
		}
		if expired.Final.Code != "zh-CN" {
			t.Fatalf("expired source must not win, got %s", expired.Final.Code)
		}
	})

	t.Run("migration partial rollback", func(t *testing.T) {
		report, _ := BuildSampleReport("migration-partial", SampleOptions{})
		m := report.Migration
		if m == nil || m.Committed || !m.RolledBack || m.FailedCount != 2 {
			t.Fatalf("expected rolled-back partial migration, got %+v", m)
		}
		ids := map[string]bool{}
		for _, item := range m.FailedItems {
			ids[item.ID] = true
		}
		if !ids["leg-mix-2"] || !ids["leg-mix-4"] {
			t.Fatalf("wrong failed items: %+v", m.FailedItems)
		}
	})

	t.Run("unknown scenario", func(t *testing.T) {
		_, apiErr := BuildSampleReport("does-not-exist", SampleOptions{})
		if apiErr == nil || apiErr.Code != "unknown_scenario" || apiErr.Status != 400 {
			t.Fatalf("expected unknown_scenario 400, got %+v", apiErr)
		}
	})
}

func TestStoreWritebackAndRetryBindsCurrentTask(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	run, apiErr := store.RunInheritance(RunInheritanceRequest{})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	task1 := run.Task
	if task1 == nil || task1.Version != 1 || task1.Kind != "inheritance" {
		t.Fatalf("bad first task: %+v", task1)
	}

	if _, apiErr = store.ResolveItem(ResolveItemRequest{ItemKey: "cf-locale-zh", Value: "zh-TW", Source: "anonymous_session"}); apiErr != nil {
		t.Fatal(apiErr)
	}
	if _, apiErr = store.ResolveItem(ResolveItemRequest{ItemKey: "cf-fallback-en", Value: "en-GB", Source: "anonymous_session"}); apiErr != nil {
		t.Fatal(apiErr)
	}
	wb, apiErr := store.Writeback(WritebackRequest{TaskID: task1.ID})
	if apiErr != nil {
		t.Fatalf("writeback failed: %+v", apiErr)
	}
	if wb.Writeback.ToVersion != 2 || wb.Preference.Language != "zh-TW" {
		t.Fatalf("bad writeback: %+v", wb.Writeback)
	}

	_, apiErr = store.Writeback(WritebackRequest{TaskID: task1.ID})
	var apiErrTyped *APIError
	if !errors.As(apiErr, &apiErrTyped) || apiErrTyped.Code != "stale_task_binding" || apiErrTyped.Status != 409 {
		t.Fatalf("expected stale_task_binding 409, got %+v", apiErr)
	}

	retry, binding, apiErr := store.RetryInheritance(RetryInheritanceRequest{TaskID: task1.ID})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if retry.Task.ID == task1.ID || retry.Task.Version != 2 || retry.Task.Kind != "inheritance_retry" {
		t.Fatalf("retry must create new task at v2: %+v", retry.Task)
	}
	if !binding.Rebound || binding.PreviousTaskID != task1.ID || binding.CurrentVersion != 2 {
		t.Fatalf("bad retry binding: %+v", binding)
	}
	if retry.Final.Code != "zh-TW" {
		t.Fatalf("confirmed preference must survive retry, got %s", retry.Final.Code)
	}

	accounts := readSourceFile(t, store.Dir(), "accounts.json")
	if accounts.Records[0].Locale != "zh-TW" {
		t.Fatalf("accounts.json not written back: %+v", accounts.Records[0])
	}
}

func TestStoreMigrationPartialKeepsCurrentThenRetryArchives(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	report, result, apiErr := store.RunMigration(MigrationRequest{InjectFailures: []string{"leg-mix-2", "leg-mix-4"}})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if result.Committed || !result.RolledBack || result.FailedCount != 2 {
		t.Fatalf("expected partial rollback: %+v", result)
	}
	if report.StoreVersion != 1 || report.Current.Language != "zh-CN" || len(report.History) != 0 {
		t.Fatalf("current preference/version/history must stay: v=%d cur=%+v hist=%d",
			report.StoreVersion, report.Current, len(report.History))
	}
	legacy := readLegacyFile(t, dir)
	for _, rec := range legacy.Records {
		if rec.Status == StatusArchived {
			t.Fatalf("legacy record %s archived after failed migration", rec.ID)
		}
	}

	retryReport, retryResult, apiErr := store.RetryMigration(MigrationRequest{}, result.TaskID)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if !retryResult.Committed || retryReport.StoreVersion != 2 {
		t.Fatalf("retry should commit at v2: result=%+v version=%d", retryResult, retryReport.StoreVersion)
	}
	if len(retryReport.History) != 1 || len(retryReport.History[0].Archived) != 5 {
		t.Fatalf("expected one history record with 5 archived settings")
	}
	if retryReport.LegacyGuard.Status != "archived_to_history" || retryReport.LegacyGuard.OverridesNewValue {
		t.Fatalf("legacy guard wrong: %+v", retryReport.LegacyGuard)
	}
	legacyAfter := readLegacyFile(t, dir)
	for _, rec := range legacyAfter.Records {
		if rec.Status != StatusArchived {
			t.Fatalf("legacy record %s not archived after success", rec.ID)
		}
	}
}

func TestResetClearsTasksAndConfirmations(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	run, _ := store.RunInheritance(RunInheritanceRequest{})
	_, _ = store.ResolveItem(ResolveItemRequest{ItemKey: "cf-locale-zh", Value: "zh-TW"})
	_, _ = store.Writeback(WritebackRequest{TaskID: run.Task.ID})
	if err := store.Reset(); err != nil {
		t.Fatal(err)
	}
	report := store.LiveReport()
	if report.StoreVersion != 1 || report.Current.Language != "zh-CN" {
		t.Fatalf("reset baseline wrong: v=%d cur=%+v", report.StoreVersion, report.Current)
	}
	if len(report.Tasks) != 0 || len(report.Writebacks) != 0 || len(report.History) != 0 {
		t.Fatalf("reset must clear task/audit history")
	}
	if report.Conflicts[0].Status != ConflictPending {
		t.Fatal("confirmations must be cleared by reset")
	}
}

func readSourceFile(t *testing.T, dir, name string) SourceFile {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	var file SourceFile
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	return file
}

func readLegacyFile(t *testing.T, dir string) LegacyFile {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "legacy_settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file LegacyFile
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	return file
}
