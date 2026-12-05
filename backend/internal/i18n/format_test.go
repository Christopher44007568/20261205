package i18n

import (
	"strings"
	"testing"
)

func TestFormatPlural(t *testing.T) {
	cases := []struct {
		locale string
		id     string
		args   map[string]string
		want   string
	}{
		{"en", MsgFilterApplied, map[string]string{"count": "1"}, "Filter applied: 1 matching record."},
		{"en", MsgFilterApplied, map[string]string{"count": "10"}, "Filter applied: 10 matching records."},
		{"zh", MsgFilterApplied, map[string]string{"count": "10"}, "已应用筛选：10 条匹配记录。"},
		{"pl", MsgFilterApplied, map[string]string{"count": "1"}, "Zastosowano filtr: 1 pasujący rekord."},
		{"pl", MsgFilterApplied, map[string]string{"count": "2"}, "Zastosowano filtr: 2 pasujące rekordy."},
		{"pl", MsgFilterApplied, map[string]string{"count": "5"}, "Zastosowano filtr: 5 pasujących rekordów."},
		{"pl", MsgFilterApplied, map[string]string{"count": "23"}, "Zastosowano filtr: 23 pasujące rekordy."},
		{
			"en", MsgBatchSummary,
			map[string]string{"batchId": "B-7", "succeeded": "1", "failed": "3"},
			"Batch B-7: 1 record succeeded, 3 records failed.",
		},
		{
			"pl", MsgBatchSummary,
			map[string]string{"batchId": "B-7", "succeeded": "2", "failed": "5"},
			"Partia B-7: 2 rekordy udały się, 5 rekordów nie udało się.",
		},
		{"en", MsgSaveSucceeded, nil, "Saved successfully."},
		{"zh", MsgSaveFailed, map[string]string{"detail": "网络超时"}, "保存失败：网络超时。"},
	}
	for _, c := range cases {
		got, err := Format(c.locale, c.id, c.args)
		if err != nil {
			t.Fatalf("Format(%q, %q) error: %v", c.locale, c.id, err)
		}
		if got != c.want {
			t.Errorf("Format(%q, %q) = %q, want %q", c.locale, c.id, got, c.want)
		}
	}
}

func TestFormatErrors(t *testing.T) {
	if _, err := Format("en", "does.not.exist", nil); err == nil {
		t.Fatal("expected error for unknown message ID")
	}
	if _, err := Format("de", MsgSaveSucceeded, nil); err == nil {
		t.Fatal("expected error for unsupported locale")
	}
	if _, err := Format("en", MsgSaveFailed, nil); err == nil ||
		!strings.Contains(err.Error(), "missing argument") {
		t.Fatalf("expected missing-argument error, got %v", err)
	}
}
