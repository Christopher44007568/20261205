// Package service hosts the local demo service: scenario sample data,
// immutable download records and the HTTP handlers the page consumes.
package service

// DocumentStatus drives whether a document may count as synced.
type DocumentStatus string

const (
	// StatusPublished documents are eligible to be marked synced.
	StatusPublished DocumentStatus = "published"
	// StatusPendingDraft is a draft under review: it exists in the list but
	// must never be counted as a synced document.
	StatusPendingDraft DocumentStatus = "pending_draft"
	// StatusArchived documents stay visible but cannot be synced.
	StatusArchived DocumentStatus = "archived"
)

// Document is the page-consumable sample representation of one document.
type Document struct {
	ID             string         `json:"id"`
	Title          string         `json:"title"`
	LanguageCode   string         `json:"languageCode"`
	DocTypeID      string         `json:"docTypeId"`
	Version        string         `json:"version"`
	Status         DocumentStatus `json:"status"`
	Synced         bool           `json:"synced"`
	LatestFileName string         `json:"latestFileName,omitempty"`
}

// CanSync reports whether the document's status allows it to be synced.
// Pending drafts are explicitly rejected so review work never masquerades as
// synchronized content.
func (d Document) CanSync() bool {
	return d.Status == StatusPublished
}

// Record is an immutable fact that one download happened. There is deliberately
// no update path: changing language or document type later only affects the
// next generated name, never a stored record.
type Record struct {
	ID           string   `json:"id"`
	DocumentID   string   `json:"documentId"`
	Title        string   `json:"title"`
	LanguageCode string   `json:"languageCode"`
	DocTypeID    string   `json:"docTypeId"`
	Version      string   `json:"version"`
	Date         string   `json:"date"`
	Sequence     int      `json:"sequence"`
	Platform     string   `json:"platform"`
	FileName     string   `json:"fileName"`
	BaseName     string   `json:"baseName"`
	Ext          string   `json:"ext"`
	Warnings     []string `json:"warnings"`
	CreatedAt    string   `json:"createdAt"`
}

// Scenario is a switchable demo context with its own documents and counters.
type Scenario struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Documents   []Document `json:"documents"`
}

// SyncStats summarizes the document list for the status cards.
type SyncStats struct {
	Total        int `json:"total"`
	Synced       int `json:"synced"`
	PendingDraft int `json:"pendingDraft"`
	// DraftsIncludedInSynced is always zero and exists so the page can assert
	// the invariant that pending drafts are never counted as synced.
	DraftsIncludedInSynced int `json:"draftsIncludedInSynced"`
}

// Conflict describes a name that is already taken and the alternative
// candidates the user may pick instead of silently overwriting.
type Conflict struct {
	ConflictingFileName string   `json:"conflictingFileName"`
	ExistingRecordID    string   `json:"existingRecordId"`
	Candidates          []string `json:"candidates"`
}
