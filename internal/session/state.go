package session

import (
	"time"

	"multilang-compare/internal/compare"
)

// Direction is the independently saved text direction of an RTL preview.
// It is stored per locale and survives hiding the locale or switching bases.
type Direction struct {
	Locale    string `json:"locale"`
	RTL       bool   `json:"rtl"`
	Dir       string `json:"dir"` // rtl | ltr
	UpdatedAt string `json:"updatedAt"`
}

// FailedBranch records a branch of a compare request that could not be
// completed, so the response can enumerate failure branches instead of
// dropping them silently.
type FailedBranch struct {
	EntryID     string `json:"entryId"`
	Source      string `json:"source"` // entry point id (two concurrent entries)
	Locale      string `json:"locale,omitempty"`
	ResourceKey string `json:"resourceKey,omitempty"`
	Reason      string `json:"reason"`
	At          string `json:"at"`
}

// Checkpoint is an immutable snapshot of the full session state. Restoring
// one re-runs the comparison while keeping provenance for every diff.
type Checkpoint struct {
	ID            string               `json:"id"`
	Label         string               `json:"label"`
	Version       int                  `json:"version"`
	BaseLocale    string               `json:"baseLocale"`
	Locales       []compare.Bundle     `json:"locales"`
	Terms         []compare.Term       `json:"terms"`
	HiddenLocales []string             `json:"hiddenLocales"`
	Directions    map[string]Direction `json:"directions"`
	CreatedAt     string               `json:"createdAt"`
	Note          string               `json:"note,omitempty"`
}

// State is the mutable session state guarded by a mutex in Session.
type State struct {
	ID             string               `json:"id"`
	Version        int                  `json:"version"`
	BaseLocale     string               `json:"baseLocale"`
	Locales        []compare.Bundle     `json:"locales"`
	Terms          []compare.Term       `json:"terms"`
	HiddenLocales  []string             `json:"hiddenLocales"`
	Directions     map[string]Direction `json:"directions"`
	Checkpoints    []Checkpoint         `json:"checkpoints"`
	FailedBranches []FailedBranch       `json:"failedBranches"`
	History        []string             `json:"history"`
	CreatedAt      string               `json:"createdAt"`
	UpdatedAt      string               `json:"updatedAt"`
}

func nowUTC() string {
	return time.Now().UTC().Format(time.RFC3339)
}
