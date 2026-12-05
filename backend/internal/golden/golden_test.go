package golden

import (
	"os"
	"path/filepath"
	"testing"

	"a11y-announcer/backend/internal/i18n"
)

func TestBuildCoversAllLocalesAndPluralBoundaries(t *testing.T) {
	set, err := Build()
	if err != nil {
		t.Fatalf("Build error: %v", err)
	}
	if len(set.Locales) != len(i18n.Locales) {
		t.Fatalf("locales = %v, want %v", set.Locales, i18n.Locales)
	}
	filterCount := map[string]int{}
	for _, sample := range set.Messages {
		if sample.MessageID == i18n.MsgFilterApplied {
			filterCount[sample.Locale]++
		}
		if sample.Text == "" {
			t.Errorf("empty rendering for %s/%s", sample.Locale, sample.MessageID)
		}
	}
	for _, locale := range i18n.Locales {
		if filterCount[locale] != len(pluralCounts) {
			t.Errorf("locale %s has %d filter samples, want %d", locale, filterCount[locale], len(pluralCounts))
		}
		if _, ok := set.BatchMessages[locale][i18n.MsgBatchSummary]; !ok {
			t.Errorf("locale %s missing batch summary", locale)
		}
	}
	if set.Batch.Failed == 0 || set.Batch.Succeeded == 0 {
		t.Fatalf("golden batch should contain both successes and failures, got %+v", set.Batch)
	}
}

func TestGoldenFileIsUpToDate(t *testing.T) {
	want := MustJSON()
	path := filepath.Join("..", "..", "testdata", "golden.json")
	got, err := os.ReadFile(path)
	if *updateFlag || err != nil {
		if writeErr := os.WriteFile(path, want, 0o644); writeErr != nil {
			t.Fatalf("write golden file: %v", writeErr)
		}
		t.Logf("regenerated %s", path)
		return
	}
	if string(got) != string(want) {
		t.Fatalf("testdata/golden.json is stale; regenerate with `go test ./... -update`")
	}
}
