package migration

import (
	"fmt"
	"strings"
)

const (
	KindLocale     = "locale"
	KindRegion     = "region"
	KindResource   = "resource"
	KindPreference = "preference"
)

const (
	PhaseLegacy   = "legacy"
	PhaseMigrated = "migrated"
)

// Item is one independently mapped legacy value. Target is the automatic
// proposal when Auto is true; manual items keep it empty until the operator
// supplies an override.
type Item struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Label      string `json:"label"`
	Old        string `json:"old"`
	Target     string `json:"target,omitempty"`
	Context    string `json:"context,omitempty"`
	Auto       bool   `json:"auto"`
	Reason     string `json:"reason,omitempty"`
	Suggestion string `json:"suggestion,omitempty"`
	Resolved   bool   `json:"resolved"`
	Issue      string `json:"issue,omitempty"`
}

type Category struct {
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Items       []Item `json:"items"`
}

type Counts struct {
	Total      int `json:"total"`
	Auto       int `json:"auto"`
	Manual     int `json:"manual"`
	Unresolved int `json:"unresolved"`
}

type Snapshot struct {
	Revision       int        `json:"revision"`
	Phase          string     `json:"phase"`
	Confirmed      bool       `json:"confirmed"`
	ConfirmedRunID string     `json:"confirmed_run_id,omitempty"`
	ConfirmedAt    string     `json:"confirmed_at,omitempty"`
	MigratedRunID  string     `json:"migrated_run_id,omitempty"`
	MigratedAt     string     `json:"migrated_at,omitempty"`
	Categories     []Category `json:"categories"`
}

// Override is an operator-supplied target for an item that could not be
// mapped automatically.
type Override struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	New  string `json:"new"`
}

type FailedItem struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Label  string `json:"label"`
	Old    string `json:"old"`
	Target string `json:"target"`
	Reason string `json:"reason"`
	Retry  bool   `json:"retryable"`
}

type ExecuteRequest struct {
	RunID         string     `json:"run_id"`
	BaseRevision  int        `json:"base_revision"`
	Attempt       int        `json:"attempt"`
	Overrides     []Override `json:"overrides"`
	InjectFailure bool       `json:"inject_failure"`
	ArchivedRunID string     `json:"archived_run_id,omitempty"`
}

type ExecuteResult struct {
	OK           bool         `json:"ok"`
	Committed    bool         `json:"committed"`
	RolledBack   bool         `json:"rolled_back"`
	RunID        string       `json:"run_id"`
	Attempt      int          `json:"attempt"`
	Revision     int          `json:"revision"`
	Phase        string       `json:"phase"`
	Counts       Counts       `json:"counts"`
	FailedItems  []FailedItem `json:"failed_items,omitempty"`
	Migrated     []Item       `json:"migrated,omitempty"`
	Message      string       `json:"message"`
	Confirmation Confirmation `json:"confirmation"`
}

type Confirmation struct {
	Confirmed      bool   `json:"confirmed"`
	ConfirmedRunID string `json:"confirmed_run_id,omitempty"`
	Revision       int    `json:"revision"`
}

type CancelResult struct {
	Canceled bool   `json:"canceled"`
	Revision int    `json:"revision"`
	Phase    string `json:"phase"`
	Message  string `json:"message"`
}

type Sample struct {
	Module               string   `json:"module"`
	Scenario             string   `json:"scenario"`
	Attempt              int      `json:"attempt"`
	Deterministic        bool     `json:"deterministic"`
	Seed                 string   `json:"seed"`
	Signature            string   `json:"signature"`
	BaseRevision         int      `json:"base_revision"`
	Counts               Counts   `json:"counts"`
	ManualIDs            []string `json:"manual_ids"`
	FailureIDs           []string `json:"failure_ids"`
	ExpectedRevision     int      `json:"expected_revision"`
	ExpectedPhase        string   `json:"expected_phase"`
	ExpectedConfirmed    bool     `json:"expected_confirmed"`
	Retryable            bool     `json:"retryable"`
	StaleGuard           bool     `json:"stale_guard"`
	LateResponseRejected bool     `json:"late_response_rejected"`
}

type ConfirmRequest struct {
	RunID    string `json:"run_id"`
	Revision int    `json:"revision"`
}

type RunRecord struct {
	RunID         string       `json:"run_id"`
	Action        string       `json:"action"`
	Status        string       `json:"status"`
	Attempt       int          `json:"attempt"`
	Revision      int          `json:"revision"`
	BaseRevision  int          `json:"base_revision"`
	At            string       `json:"at"`
	Message       string       `json:"message"`
	FailedItems   []FailedItem `json:"failed_items,omitempty"`
	MigratedCount int          `json:"migrated_count,omitempty"`
	Stale         bool         `json:"stale"`
}

type History struct {
	Runs []RunRecord `json:"runs"`
}

type PlanIssue struct {
	Kind    string `json:"kind"`
	ID      string `json:"id"`
	Message string `json:"message"`
}

type Plan struct {
	Revision   int         `json:"revision"`
	Phase      string      `json:"phase"`
	Categories []Category  `json:"categories"`
	Counts     Counts      `json:"counts"`
	Unresolved []Item      `json:"unresolved"`
	Issues     []PlanIssue `json:"issues"`
	Ready      bool        `json:"ready"`
}

type LegacyEntry struct {
	Entry     string `json:"entry"`
	Blocked   bool   `json:"blocked"`
	Phase     string `json:"phase"`
	Revision  int    `json:"revision"`
	Prompt    string `json:"prompt,omitempty"`
	OldLocale string `json:"old_locale,omitempty"`
	OldRegion string `json:"old_region,omitempty"`
}

// APIError is returned by the engine for convention errors.
type APIError struct {
	Status    int
	Code      string
	Message   string
	Retryable bool
	Details   map[string]any
}

func (e *APIError) Error() string { return e.Code + ": " + e.Message }

func apiError(status int, code, message string, retryable bool, details map[string]any) *APIError {
	return &APIError{Status: status, Code: code, Message: message, Retryable: retryable, Details: details}
}

func cloneItems(items []Item) []Item {
	out := make([]Item, len(items))
	copy(out, items)
	return out
}

func countItems(categories []Category) Counts {
	var c Counts
	for _, cat := range categories {
		for _, item := range cat.Items {
			c.Total++
			if item.Auto {
				c.Auto++
			} else {
				c.Manual++
			}
			if !item.Resolved {
				c.Unresolved++
			}
		}
	}
	return c
}

func normalizeOverride(o Override) Override {
	return Override{Kind: strings.TrimSpace(o.Kind), ID: strings.TrimSpace(o.ID), New: strings.TrimSpace(o.New)}
}

func fmtCounts(c Counts) string {
	return fmt.Sprintf("%d 项，自动 %d / 需指定 %d", c.Total, c.Auto, c.Manual)
}
