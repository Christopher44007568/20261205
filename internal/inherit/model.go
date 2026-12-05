// Package inherit implements the user-language preference inheritor: it merges
// language choices from the anonymous session, the device region and the
// local account, handles variant conflicts / invalid codes / expired settings
// item by item, and runs the old-settings migration with all-or-nothing
// commit semantics and version-bound retry tasks.
package inherit

import "time"

const (
	ServiceName  = "用户语言偏好继承器"
	Version      = "1.0.0"
	APIVersion   = "v1"
	ContractName = "user-language-preference-inheritance"
	ContractRev  = "v1"
)

// Source identifiers — every merged value keeps its origin.
const (
	SourceAnonymousSession = "anonymous_session"
	SourceDeviceRegion     = "device_region"
	SourceAccount          = "account"
)

// Issue / conflict / task statuses.
const (
	StatusActive   = "active"
	StatusInvalid  = "invalid"
	StatusExpired  = "expired"
	StatusArchived = "archived"

	ConflictPending  = "pending"
	ConflictResolved = "resolved"

	IssueInvalidCode = "invalid_code"
	IssueExpired     = "expired"
	IssueVariant     = "regional_variant_conflict"
	IssueMismatch    = "language_mismatch_conflict"
	IssueMigration   = "migration_failure"

	TaskRunning     = "running"
	TaskCompleted   = "completed"
	TaskPartialFail = "partial_failed"
	TaskSuperseded  = "superseded"

	MigrationPlanned     = "planned"
	MigrationSucceeded   = "succeeded"
	MigrationPartialFail = "partial_failed"
	MigrationRolledBack  = "rolled_back"
)

// SourceRecord is one raw language choice stored in a local source file.
type SourceRecord struct {
	Source    string     `json:"source"`
	RecordID  string     `json:"record_id"`
	OwnerID   string     `json:"owner_id,omitempty"`
	Locale    string     `json:"locale"`
	Fallback  []string   `json:"fallback,omitempty"`
	UpdatedAt time.Time  `json:"updated_at"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	Label     string     `json:"label,omitempty"`
	SchemaVer int        `json:"schema_version,omitempty"`
	Archived  bool       `json:"archived,omitempty"`
	Note      string     `json:"note,omitempty"`
}

// SourceView is the processed, provenance-preserving view of a SourceRecord.
type SourceView struct {
	Source          string     `json:"source"`
	SourceLabel     string     `json:"source_label"`
	RecordID        string     `json:"record_id"`
	OwnerID         string     `json:"owner_id,omitempty"`
	RawCode         string     `json:"raw_code"`
	NormalizedCode  string     `json:"normalized_code,omitempty"`
	Macro           string     `json:"macro,omitempty"`
	Region          string     `json:"region,omitempty"`
	DisplayName     string     `json:"display_name,omitempty"`
	Direction       string     `json:"direction,omitempty"`
	Valid           bool       `json:"valid"`
	AliasUsed       bool       `json:"alias_used,omitempty"`
	Status          string     `json:"status"`
	Included        bool       `json:"included"`
	ExclusionReason string     `json:"exclusion_reason,omitempty"`
	Reasons         []string   `json:"reasons,omitempty"`
	Fallback        []string   `json:"fallback,omitempty"`
	UpdatedAt       time.Time  `json:"updated_at"`
	ExpiresAt       *time.Time `json:"expires_at,omitempty"`
	Note            string     `json:"note,omitempty"`
}

// Resolution is a per-field / per-item user decision.
type Resolution struct {
	ItemKey     string    `json:"item_key"`
	Field       string    `json:"field"`
	Value       string    `json:"value"`
	Source      string    `json:"source,omitempty"`
	ConfirmedBy string    `json:"confirmed_by,omitempty"`
	ConfirmedAt time.Time `json:"confirmed_at"`
}

// ConflictOption is one selectable candidate for a conflict field.
type ConflictOption struct {
	Value       string `json:"value"`
	Label       string `json:"label"`
	Source      string `json:"source"`
	SourceLabel string `json:"source_label"`
	RawCode     string `json:"raw_code"`
	Recommended bool   `json:"recommended,omitempty"`
}

// Conflict is one field-level disagreement, confirmed item by item.
type Conflict struct {
	ID         string           `json:"id"`
	ItemKey    string           `json:"item_key"`
	Field      string           `json:"field"`
	FieldLabel string           `json:"field_label"`
	Kind       string           `json:"kind"`
	Macro      string           `json:"macro,omitempty"`
	Status     string           `json:"status"`
	Message    string           `json:"message"`
	Options    []ConflictOption `json:"options"`
	Resolution *Resolution      `json:"resolution,omitempty"`
}

// Issue is a single processed problem item (invalid code / expiry / etc.).
type Issue struct {
	ID          string         `json:"id"`
	Kind        string         `json:"kind"`
	Field       string         `json:"field"`
	Source      string         `json:"source,omitempty"`
	SourceLabel string         `json:"source_label,omitempty"`
	RecordID    string         `json:"record_id,omitempty"`
	RawValue    string         `json:"raw_value"`
	Message     string         `json:"message"`
	Status      string         `json:"status"`
	Suggestion  string         `json:"suggestion,omitempty"`
	Resolution  *Resolution    `json:"resolution,omitempty"`
	Details     map[string]any `json:"details,omitempty"`
}

// Preference is the committed current usable language preference.
type Preference struct {
	OwnerID         string            `json:"owner_id"`
	Language        string            `json:"language"`
	DisplayName     string            `json:"display_name"`
	Direction       string            `json:"direction"`
	Fallback        []string          `json:"fallback,omitempty"`
	ConfirmedFields map[string]string `json:"confirmed_fields,omitempty"`
	Source          string            `json:"source"`
	UpdatedAt       time.Time         `json:"updated_at"`
	StoreVersion    int               `json:"store_version,omitempty"`
}

// LegacySetting is an old-schema language setting waiting for migration.
type LegacySetting struct {
	ID            string     `json:"id"`
	SchemaVersion int        `json:"schema_version"`
	OwnerID       string     `json:"owner_id"`
	LegacyLang    string     `json:"lang"`
	LegacyRegion  string     `json:"region,omitempty"`
	UpdatedAt     time.Time  `json:"updated_at"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	Status        string     `json:"status,omitempty"`
	MigratedAt    *time.Time `json:"migrated_at,omitempty"`
	Note          string     `json:"note,omitempty"`
}

// MigrationItemResult is the per-item migration outcome.
type MigrationItemResult struct {
	ID         string     `json:"id"`
	RawCode    string     `json:"raw_code"`
	Normalized string     `json:"normalized,omitempty"`
	Status     string     `json:"status"` // migrated | invalid | expired | failed | skipped
	Reason     string     `json:"reason,omitempty"`
	Source     string     `json:"source"`
	UpdatedAt  time.Time  `json:"updated_at"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
}

// MigrationResult is the staged/atomic migration outcome.
type MigrationResult struct {
	TaskID         string                `json:"task_id,omitempty"`
	Scenario       string                `json:"scenario,omitempty"`
	Simulated      bool                  `json:"simulated,omitempty"`
	Status         string                `json:"status"`
	Committed      bool                  `json:"committed"`
	RolledBack     bool                  `json:"rolled_back"`
	FromVersion    int                   `json:"from_version"`
	ToVersion      int                   `json:"to_version,omitempty"`
	Total          int                   `json:"total"`
	MigratedCount  int                   `json:"migrated_count"`
	InvalidCount   int                   `json:"invalid_count"`
	ExpiredCount   int                   `json:"expired_count"`
	FailedCount    int                   `json:"failed_count"`
	Items          []MigrationItemResult `json:"items"`
	FailedItems    []MigrationItemResult `json:"failed_items,omitempty"`
	StagedLanguage string                `json:"staged_language,omitempty"`
	Message        string                `json:"message"`
	InjectFailures []string              `json:"inject_failures,omitempty"`
}

// MigrationHistoryRecord is the archive entry written only after a
// successful migration; old settings live here and never override new values.
type MigrationHistoryRecord struct {
	ID          string          `json:"id"`
	TaskID      string          `json:"task_id"`
	At          time.Time       `json:"at"`
	FromVersion int             `json:"from_version"`
	ToVersion   int             `json:"to_version"`
	Count       int             `json:"count"`
	NewLanguage string          `json:"new_language"`
	Archived    []LegacySetting `json:"archived_settings"`
}

// TaskRecord is a version-bound inheritance/migration task. Every retry or
// re-run creates a NEW task bound to the current store version.
type TaskRecord struct {
	ID          string     `json:"task_id"`
	Kind        string     `json:"kind"` // inheritance | inheritance_retry | migration | migration_retry
	Version     int        `json:"version"`
	Scenario    string     `json:"scenario,omitempty"`
	Status      string     `json:"status"`
	RetryOf     string     `json:"retry_of,omitempty"`
	Attempt     int        `json:"attempt"`
	CreatedAt   time.Time  `json:"created_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	Message     string     `json:"message,omitempty"`
}

// WritebackRecord audits a UI data write-back.
type WritebackRecord struct {
	ID          string    `json:"id"`
	At          time.Time `json:"at"`
	TaskID      string    `json:"task_id"`
	FromVersion int       `json:"from_version"`
	ToVersion   int       `json:"to_version"`
	Language    string    `json:"language"`
	Resolutions int       `json:"resolution_count"`
}

// RetryBinding describes the new-task binding produced by a retry.
type RetryBinding struct {
	Rebound         bool   `json:"rebound"`
	PreviousTaskID  string `json:"previous_task_id,omitempty"`
	PreviousVersion int    `json:"previous_version,omitempty"`
	CurrentVersion  int    `json:"current_version"`
	NewTaskID       string `json:"new_task_id"`
	NewTaskKind     string `json:"new_task_kind"`
	Message         string `json:"message"`
}

// FinalLanguage is the resolved inheritance outcome.
type FinalLanguage struct {
	Code             string            `json:"code"`
	Language         string            `json:"language"`
	DisplayName      string            `json:"display_name"`
	Direction        string            `json:"direction"`
	Basis            string            `json:"basis"`
	BasisLabel       string            `json:"basis_label"`
	ResolvedFields   map[string]string `json:"resolved_fields"`
	PendingConflicts int               `json:"pending_conflicts"`
	CanWriteBack     bool              `json:"can_write_back"`
}

// Report is the conventional contract payload returned by the inheritance
// endpoints (including the Go test/sample endpoint).
type Report struct {
	Contract       string                   `json:"contract"`
	ContractRev    string                   `json:"contract_rev"`
	Service        string                   `json:"service"`
	Version        string                   `json:"version"`
	Scenario       string                   `json:"scenario"`
	ScenarioTitle  string                   `json:"scenario_title,omitempty"`
	ScenarioDesc   string                   `json:"scenario_description,omitempty"`
	Highlights     []string                 `json:"scenario_highlights,omitempty"`
	Now            time.Time                `json:"now"`
	Deterministic  bool                     `json:"deterministic"`
	StoreVersion   int                      `json:"store_version"`
	Task           *TaskRecord              `json:"task,omitempty"`
	RetryBinding   *RetryBinding            `json:"retry_binding,omitempty"`
	Sources        []SourceView             `json:"sources"`
	Issues         []Issue                  `json:"issues"`
	Conflicts      []Conflict               `json:"conflicts"`
	Final          FinalLanguage            `json:"final"`
	Current        *Preference              `json:"current_preference,omitempty"`
	Migration      *MigrationResult         `json:"migration,omitempty"`
	MigrationPlan  *MigrationResult         `json:"migration_plan,omitempty"`
	History        []MigrationHistoryRecord `json:"migration_history,omitempty"`
	Writebacks     []WritebackRecord        `json:"writebacks,omitempty"`
	Tasks          []TaskRecord             `json:"tasks,omitempty"`
	LegacyGuard    *LegacyGuard             `json:"legacy_guard,omitempty"`
	ContractFields map[string]string        `json:"contract_fields,omitempty"`
}

// LegacyGuard states that archived old settings no longer override new values.
type LegacyGuard struct {
	Status            string `json:"status"` // active_pending | archived_to_history
	ActiveLegacyCount int    `json:"active_legacy_count"`
	ArchivedCount     int    `json:"archived_count"`
	OverridesNewValue bool   `json:"overrides_new_value"`
	Message           string `json:"message"`
}

// APIError is a domain error carrying the stable error contract.
type APIError struct {
	Status    int            `json:"-"`
	Code      string         `json:"code"`
	Message   string         `json:"message"`
	Retryable bool           `json:"retryable"`
	Details   map[string]any `json:"details,omitempty"`
}

func (e *APIError) Error() string { return e.Code + ": " + e.Message }
