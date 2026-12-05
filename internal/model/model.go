package model

// FieldDef describes one address field inside a regional address format.
// Labels and placeholders are keyed by locale; clients fall back to "en".
type FieldDef struct {
	Key          string            `json:"key"`
	Labels       map[string]string `json:"labels"`
	Placeholders map[string]string `json:"placeholders,omitempty"`
	Required     bool              `json:"required"`
}

// PreviewLine is one rendered line of the local address preview.
// Non-empty values of Keys are joined with Sep.
type PreviewLine struct {
	Keys []string `json:"keys"`
	Sep  string   `json:"sep"`
}

// PostalRule captures the per-region postal-code validation contract.
type PostalRule struct {
	Key       string            `json:"key"`
	Required  bool              `json:"required"`
	Pattern   string            `json:"pattern"`
	MaxLength int               `json:"maxLength"`
	Example   string            `json:"example"`
	Labels    map[string]string `json:"labels"`
}

// RegionFormat is the full address format of one target region.
type RegionFormat struct {
	Code    string        `json:"code"`
	Name    string        `json:"name"`
	Locale  string        `json:"locale"`
	Dir     string        `json:"dir"` // "ltr" or "rtl"
	Fields  []FieldDef    `json:"fields"`
	Postal  PostalRule    `json:"postal"`
	Preview []PreviewLine `json:"preview"`
}

// SampleResult is the reproducible payload returned by the Go simulator.
type SampleResult struct {
	Region    string            `json:"region"`
	Seed      string            `json:"seed"`
	Checksum  string            `json:"checksum"`
	Values    map[string]string `json:"values"`
	Cancelled bool              `json:"cancelled"`
}

// ValidateRequest is the payload of POST /api/validate.
type ValidateRequest struct {
	Region string            `json:"region"`
	Values map[string]string `json:"values"`
}

// FieldError describes one validation failure.
type FieldError struct {
	Key     string `json:"key"`
	Message string `json:"message"`
}

// ValidateResponse reports per-field validation results.
type ValidateResponse struct {
	Valid  bool         `json:"valid"`
	Errors []FieldError `json:"errors"`
}
