// Package golden produces the reproducible sample set used to reconcile the
// Go simulator with the web announcer. The same data is served over HTTP and
// checked into testdata/golden.json by `go test ./...`.
package golden

import (
	"encoding/json"

	"a11y-announcer/backend/internal/i18n"
	"a11y-announcer/backend/internal/simulator"
)

// Sample is one expected announcement rendering.
type Sample struct {
	Locale    string            `json:"locale"`
	MessageID string            `json:"messageId"`
	Args      map[string]string `json:"args"`
	Text      string            `json:"text"`
}

// SampleSet bundles rendered messages plus a deterministic batch simulation.
type SampleSet struct {
	SchemaVersion int                          `json:"schemaVersion"`
	Locales       []string                     `json:"locales"`
	Messages      []Sample                     `json:"messages"`
	Batch         simulator.BatchResult        `json:"batch"`
	BatchMessages map[string]map[string]string `json:"batchMessages"`
}

// PluralCounts drives the plural-rule coverage samples (en/zh/pl boundaries).
var pluralCounts = []int{1, 2, 5, 12, 22}

const fixedBatchID = "B-GOLDEN"

var fixedRecords = []string{"r-1", "r-2", "r-3", "r-4", "r-5", "r-6"}

// Build renders the full sample set.
func Build() (*SampleSet, error) {
	set := &SampleSet{
		SchemaVersion: 1,
		Locales:       i18n.Locales,
		Messages:      []Sample{},
		BatchMessages: map[string]map[string]string{},
	}
	for _, locale := range i18n.Locales {
		simple, err := simpleSamples(locale)
		if err != nil {
			return nil, err
		}
		set.Messages = append(set.Messages, simple...)
		for _, count := range pluralCounts {
			args := map[string]string{"count": i18n.QuoteNumber(count)}
			text, err := i18n.Format(locale, i18n.MsgFilterApplied, args)
			if err != nil {
				return nil, err
			}
			set.Messages = append(set.Messages, Sample{
				Locale:    locale,
				MessageID: i18n.MsgFilterApplied,
				Args:      args,
				Text:      text,
			})
		}
	}
	set.Batch = simulator.SimulateBatch(fixedBatchID, fixedRecords, 1)
	for _, locale := range i18n.Locales {
		summaryArgs := map[string]string{
			"batchId":   set.Batch.BatchID,
			"succeeded": i18n.QuoteNumber(set.Batch.Succeeded),
			"failed":    i18n.QuoteNumber(set.Batch.Failed),
		}
		summary, err := i18n.Format(locale, i18n.MsgBatchSummary, summaryArgs)
		if err != nil {
			return nil, err
		}
		failureArgs := map[string]string{
			"batchId": set.Batch.BatchID,
			"detail":  simulator.FailureDetail(set.Batch),
		}
		failure, err := i18n.Format(locale, i18n.MsgBatchFailed, failureArgs)
		if err != nil {
			return nil, err
		}
		set.BatchMessages[locale] = map[string]string{
			i18n.MsgBatchSummary: summary,
			i18n.MsgBatchFailed:  failure,
		}
	}
	return set, nil
}

func simpleSamples(locale string) ([]Sample, error) {
	specs := []struct {
		id   string
		args map[string]string
	}{
		{i18n.MsgSaveSucceeded, nil},
		{i18n.MsgSaveFailed, map[string]string{"detail": "network timeout"}},
		{i18n.MsgErrorGeneric, map[string]string{"detail": "disk full"}},
	}
	out := make([]Sample, 0, len(specs))
	for _, spec := range specs {
		text, err := i18n.Format(locale, spec.id, spec.args)
		if err != nil {
			return nil, err
		}
		out = append(out, Sample{
			Locale:    locale,
			MessageID: spec.id,
			Args:      spec.args,
			Text:      text,
		})
	}
	return out, nil
}

// MustJSON is Build + marshal, panicking on programmer error.
func MustJSON() []byte {
	set, err := Build()
	if err != nil {
		panic(err)
	}
	data, err := json.MarshalIndent(set, "", "  ")
	if err != nil {
		panic(err)
	}
	return append(data, '\n')
}
