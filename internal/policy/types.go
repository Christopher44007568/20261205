// Package policy defines the focus-visibility policy model, validation and
// atomic persistence used by the local editor backend.
package policy

// Ring describes a single focus ring configuration.
type Ring struct {
	Color       string  `json:"color"`
	Width       int     `json:"width"`
	Offset      int     `json:"offset"`
	Opacity     int     `json:"opacity"`
	Style       string  `json:"style"`
	ContrastMin float64 `json:"contrastMin"`
}

// Policy is the full focus-visibility strategy. JSON field order is the
// canonical order returned by every API response.
type Policy struct {
	Version      int    `json:"version"`
	Name         string `json:"name"`
	Default      Ring   `json:"default"`
	Keyboard     Ring   `json:"keyboard"`
	Mouse        Ring   `json:"mouse"`
	Touch        Ring   `json:"touch"`
	HighContrast Ring   `json:"highContrast"`
	PreviewOnly  bool   `json:"previewOnly"`
	UpdatedAt    string `json:"updatedAt"`
}

// Theme is a read-only production theme shipped with the editor. Drafts and
// imports never mutate these values.
type Theme struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Surface    string `json:"surface"`
	Text       string `json:"text"`
	Production bool   `json:"production"`
	FocusColor string `json:"focusColor"`
}

// Issue describes a single validation problem. Field order is stable.
type Issue struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Message string `json:"message"`
}
