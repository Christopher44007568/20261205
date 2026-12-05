package lab

import "time"

// Locale describes one copy language used by the fixtures.
type Locale struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Tag     string `json:"tag"`
	Reading string `json:"reading"`
}

// Sample is a local component fixture. The HTML may contain {{copy:key}}
// placeholders, which the renderer replaces without touching component logic.
type Sample struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	HTML        string `json:"html"`
	Style       string `json:"style"`
	Revision    int64  `json:"revision"`
	ContentHash string `json:"content_hash"`
}

// Instance is an immutable request-scoped copy of the workbench catalog.
// Every request receives a different ID, even when requests are concurrent.
type Instance struct {
	InstanceID      string                       `json:"instance_id"`
	IssuedAt        time.Time                    `json:"issued_at"`
	CatalogRevision int64                        `json:"catalog_revision"`
	Sample          Sample                       `json:"sample"`
	Locales         []Locale                     `json:"locales"`
	Strings         map[string]map[string]string `json:"strings"`
	Samples         []Sample                     `json:"samples"`
}

// SampleUpdate is the editable portion of a sample. ExpectedRevision is
// optional; when present it guards against overwriting another editor.
type SampleUpdate struct {
	HTML             string `json:"html"`
	ExpectedRevision *int64 `json:"expected_revision,omitempty"`
}
