// Package store holds the in-memory sample catalogue, revision history and
// confirmed media-query selections used by the request handlers.
package store

import "time"

// Variant is one visual state of a component, gated by a media query.
type Variant struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Query string `json:"query"`
	Notes string `json:"notes,omitempty"`
}

// Component groups all selectable variants for one UI element.
type Component struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Variants []Variant `json:"variants"`
}

// Sample is one revision of the sample payload for a business ID.
type Sample struct {
	BizID       string      `json:"bizId"`
	Revision    int         `json:"revision"`
	PublishedAt time.Time   `json:"publishedAt"`
	Components  []Component `json:"components"`
}

// ConfirmedSelection is a locked media-query choice made by the user.
type ConfirmedSelection struct {
	BizID       string    `json:"bizId"`
	ComponentID string    `json:"componentId"`
	Query       string    `json:"query"`
	Label       string    `json:"label"`
	ConfirmedAt time.Time `json:"confirmedAt"`
}

// key for per-component selections.
func selectionKey(bizID, componentID string) string {
	return bizID + "|" + componentID
}
