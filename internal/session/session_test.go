package session

import (
	"sync"
	"testing"

	"multilang-compare/internal/compare"
)

func testInput() CreateInput {
	return CreateInput{
		BaseLocale: "en",
		Locales: []compare.Bundle{
			{Locale: "en", Name: "English", Items: map[string]string{
				"greeting": "Hello {{name}}",
				"logout":   "Log out",
			}},
			{Locale: "zh", Name: "中文", Items: map[string]string{
				"greeting": "你好 {{name}}",
			}},
			{Locale: "ar", Name: "العربية", RTL: true, Items: map[string]string{
				"greeting": "مرحبا",
				"logout":   "تسجيل الخروج",
			}},
		},
	}
}

func TestCreateAndPatchSingleKey(t *testing.T) {
	store := NewStore()
	sess, resp, _, err := store.Create(testInput(), "entry-a")
	if err != nil {
		t.Fatal(err)
	}
	if resp.TotalDiffs == 0 {
		t.Fatal("expected initial diffs")
	}

	resp, _, err = sess.PatchKey("ar", "greeting", "مرحبا {{name}}", "entry-a")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range resp.Rows {
		if row.Key != "greeting" {
			for _, entry := range row.Entries {
				if entry.Locale == "ar" && len(entry.DiffSources) > 0 {
					if entry.DiffSources[0].Origin != "compare" {
						t.Fatalf("untouched row origin changed: %+v", entry.DiffSources)
					}
				}
			}
			continue
		}
		for _, entry := range row.Entries {
			if entry.Locale == "ar" {
				if len(entry.Diffs) != 0 {
					t.Fatalf("patched key still has diffs: %+v", entry.Diffs)
				}
			}
		}
	}

	state, _, _ := sess.Snapshot()
	if state.Version != 2 {
		t.Fatalf("expected version 2 after create+patch, got %d", state.Version)
	}
}

func TestHideDoesNotDeleteAndDirectionPersists(t *testing.T) {
	store := NewStore()
	sess, resp, _, err := store.Create(testInput(), "entry-a")
	if err != nil {
		t.Fatal(err)
	}
	fullRows := len(resp.Rows)

	hidden, _ := sess.SetHidden([]string{"ar"}, "entry-a")
	if len(hidden) != 1 || hidden[0] != "ar" {
		t.Fatalf("unexpected hidden list: %v", hidden)
	}
	state, _, _ := sess.Snapshot()
	if _, ok := state.Directions["ar"]; ok {
		t.Fatal("direction should not exist yet")
	}
	dir, err := sess.SetDirection("ar", true, "entry-b")
	if err != nil || dir.Dir != "rtl" {
		t.Fatalf("direction save failed: %+v err=%v", dir, err)
	}

	// Unhide: every row and locale must still be present, nothing was deleted.
	if _, _ = sess.SetHidden([]string{}, "entry-a"); len(sess.ListCheckpoints()) != 0 {
		t.Fatal("unexpected checkpoints")
	}
	state, _, _ = sess.Snapshot()
	if len(state.Locales) != 3 {
		t.Fatalf("locale deleted by hide/unhide: %d", len(state.Locales))
	}
	if state.Directions["ar"].Dir != "rtl" {
		t.Fatal("RTL direction did not persist independently")
	}
	resp, _, _ = sess.Compare("entry-a")
	if len(resp.Rows) != fullRows {
		t.Fatalf("rows disappeared: %d vs %d", len(resp.Rows), fullRows)
	}
}

func TestCheckpointRestoreProvenance(t *testing.T) {
	store := NewStore()
	sess, _, _, err := store.Create(testInput(), "entry-a")
	if err != nil {
		t.Fatal(err)
	}
	cp := sess.CreateCheckpoint("before-fix", "initial", "entry-a")

	if _, _, err := sess.PatchKey("ar", "greeting", "مرحبا {{name}}", "entry-a"); err != nil {
		t.Fatal(err)
	}
	resp, _, err := sess.Restore(cp.ID, "entry-b")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range resp.Rows {
		for _, entry := range row.Entries {
			for _, src := range entry.DiffSources {
				if src.Origin != "restore" || src.ResourceKey != row.Key {
					t.Fatalf("restore provenance broken: %+v", src)
				}
				if src.Entry == "" {
					t.Fatal("diff source entry id missing after restore")
				}
			}
		}
	}
	arGreeting := compare.Row{}
	for _, row := range resp.Rows {
		if row.Key == "greeting" {
			arGreeting = row
		}
	}
	for _, entry := range arGreeting.Entries {
		if entry.Locale == "ar" && len(entry.Diffs) == 0 {
			t.Fatal("restored state should show the original missing-variable diff again")
		}
	}
}

func TestSwitchBaseRecomputes(t *testing.T) {
	store := NewStore()
	sess, resp, _, err := store.Create(testInput(), "entry-a")
	if err != nil {
		t.Fatal(err)
	}
	enDiffs := resp.TotalDiffs
	resp, _, err = sess.SetBase("ar", "entry-b")
	if err != nil {
		t.Fatal(err)
	}
	if resp.BaseLocale != "ar" || resp.TotalDiffs == enDiffs {
		t.Fatalf("base switch did not recompute stats: %d vs %d", enDiffs, resp.TotalDiffs)
	}
}

func TestConcurrentEntries(t *testing.T) {
	store := NewStore()
	sess, _, _, err := store.Create(testInput(), "entry-a")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for round := 0; round < 20; round++ {
		wg.Add(3)
		go func(n int) {
			defer wg.Done()
			_, _, _ = sess.PatchKey("ar", "greeting", "مرحبا {{name}}", "entry-a")
		}(round)
		go func() {
			defer wg.Done()
			_, _ = sess.SetHidden([]string{"zh"}, "entry-b")
		}()
		go func() {
			defer wg.Done()
			_, _ = sess.SetDirection("ar", true, "entry-b")
		}()
	}
	wg.Wait()
	state, failed, history := sess.Snapshot()
	if len(failed) != 0 {
		t.Fatalf("unexpected failed branches: %+v", failed)
	}
	if state.Version < 22 {
		t.Fatalf("lost updates under concurrency: version=%d", state.Version)
	}
	if len(history) < 40 {
		t.Fatalf("history missing provenance entries: %d", len(history))
	}
}
