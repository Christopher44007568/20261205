// Package simulator is the deterministic Go interface simulator used when
// testing localized accessibility announcements locally. Every response is
// derived from the request payload, so the frontend and the backend can
// reconcile against identical samples.
package simulator

import (
	"fmt"

	"a11y-announcer/backend/internal/i18n"
)

// Failure is one record that failed inside a batch.
type Failure struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// BatchResult is the deterministic outcome of a batch simulation.
type BatchResult struct {
	BatchID    string    `json:"batchId"`
	Total      int       `json:"total"`
	Succeeded  int       `json:"succeeded"`
	Failed     int       `json:"failed"`
	Failures   []Failure `json:"failures"`
	RetryToken string    `json:"retryToken"`
}

// SimulateBatch returns a reproducible result for a batch request.
// Failures are derived from the record index: record i fails when
// i % 3 == 2, which yields a stable, reviewable sample instead of randomness.
func SimulateBatch(batchID string, recordIDs []string, attempt int) BatchResult {
	failures := []Failure{}
	for index, id := range recordIDs {
		if index%3 == 2 {
			failures = append(failures, Failure{
				ID:     id,
				Reason: fmt.Sprintf("simulated rejection of record %d", index+1),
			})
		}
	}
	failed := len(failures)
	return BatchResult{
		BatchID:    batchID,
		Total:      len(recordIDs),
		Succeeded:  len(recordIDs) - failed,
		Failed:     failed,
		Failures:   failures,
		RetryToken: fmt.Sprintf("%s#%d", batchID, attempt),
	}
}

// FailureDetail renders a human-readable detail string for a failed batch.
func FailureDetail(result BatchResult) string {
	if result.Failed == 0 {
		return ""
	}
	return fmt.Sprintf("%d record(s) rejected, first id: %s", result.Failed, result.Failures[0].ID)
}

// RenderMessage formats one message through the shared i18n catalog.
func RenderMessage(locale, messageID string, args map[string]string) (string, error) {
	return i18n.Format(locale, messageID, args)
}

// MessageIDs exposes the shared catalog IDs for HTTP handlers.
func MessageIDs() map[string]string {
	return map[string]string{
		"saveSucceeded": i18n.MsgSaveSucceeded,
		"saveFailed":    i18n.MsgSaveFailed,
		"filterApplied": i18n.MsgFilterApplied,
		"batchSummary":  i18n.MsgBatchSummary,
		"batchFailed":   i18n.MsgBatchFailed,
		"errorGeneric":  i18n.MsgErrorGeneric,
	}
}
