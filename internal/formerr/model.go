// Package formerr implements a multilingual form error presenter.
//
// The core invariant is that an error is stored as a stable Code plus
// structured Params (never as a concatenated message string). Field identity
// (FieldKey) and focus selectors are locale-independent, so switching the
// user's language re-renders messages without moving field focus or touching
// form data.
package formerr

import (
	"formerr/internal/i18n"
)

// Severity orders how urgent a field error is.
type Severity string

const (
	SeverityCritical Severity = "critical"
	SeverityError    Severity = "error"
	SeverityWarning  Severity = "warning"
	SeverityInfo     Severity = "info"
)

// Rank returns a comparable severity weight; larger means more severe.
func (s Severity) Rank() int {
	switch s {
	case SeverityCritical:
		return 4
	case SeverityError:
		return 3
	case SeverityWarning:
		return 2
	case SeverityInfo:
		return 1
	default:
		return 0
	}
}

// NormalizeSeverity maps empty/unknown severity values to SeverityError, the
// safe default for a validation failure.
func NormalizeSeverity(severity Severity) Severity {
	if severity.Rank() == 0 {
		return SeverityError
	}
	return severity
}

// FieldKey is the stable, locale-independent identity of a form field
// (for example "email"). It drives anchors, focus and merge grouping.
type FieldKey string

// ErrorRecord is the persisted, language-independent error fact. Code and
// Params are stored as separate fields; Message is never stored here.
type ErrorRecord struct {
	ID       string      `json:"id"`
	Field    FieldKey    `json:"field"`
	Code     i18n.Code   `json:"code"`
	Params   i18n.Params `json:"params,omitempty"`
	Severity Severity    `json:"severity,omitempty"`
	SourceID string      `json:"sourceId,omitempty"`
}

// FormData is the user-entered form state. The presenter only reads it (and
// the HTML renderer echoes it); message updates never mutate it.
type FormData map[string]any

// Clone returns a deep-ish copy sufficient for JSON-scalar form values.
func (d FormData) Clone() FormData {
	if d == nil {
		return FormData{}
	}
	clone := make(FormData, len(d))
	for key, value := range d {
		clone[key] = value
	}
	return clone
}

// FieldSpec describes the stable anchor of a field.
type FieldSpec struct {
	Key       FieldKey  `json:"key"`
	LabelCode i18n.Code `json:"labelCode,omitempty"`
	ElementID string    `json:"elementId,omitempty"`
	Selector  string    `json:"selector,omitempty"`
}

// FieldRegistry resolves locale-independent anchors for fields. Unknown fields
// get deterministic defaults derived from their key, so presentation never
// depends on catalog contents or language.
type FieldRegistry struct {
	specs map[FieldKey]FieldSpec
}

// NewFieldRegistry builds a registry from explicit field specs.
func NewFieldRegistry(specs ...FieldSpec) *FieldRegistry {
	registry := &FieldRegistry{specs: make(map[FieldKey]FieldSpec, len(specs))}
	for _, spec := range specs {
		registry.specs[spec.Key] = spec
	}
	return registry
}

// Spec returns the registered spec or a deterministic default.
func (r *FieldRegistry) Spec(key FieldKey) FieldSpec {
	if r != nil {
		if spec, ok := r.specs[key]; ok {
			if spec.Key == "" {
				spec.Key = key
			}
			return spec
		}
	}
	return FieldSpec{Key: key, ElementID: DefaultElementID(key)}
}

// DefaultElementID returns the stable DOM id for a field key.
func DefaultElementID(key FieldKey) string {
	return "field-" + string(key)
}

// ElementID returns the anchor element id for a field.
func (r *FieldRegistry) ElementID(key FieldKey) string {
	spec := r.Spec(key)
	if spec.ElementID != "" {
		return spec.ElementID
	}
	return DefaultElementID(key)
}

// FocusSelector returns the CSS selector used to move focus to the field.
// It is identical in every language.
func (r *FieldRegistry) FocusSelector(key FieldKey) string {
	spec := r.Spec(key)
	if spec.Selector != "" {
		return spec.Selector
	}
	return "#" + r.ElementID(key)
}

// Diagnostic captures everything needed to diagnose an unknown error code.
type Diagnostic struct {
	Field  FieldKey    `json:"field"`
	Locale string      `json:"locale"`
	Code   i18n.Code   `json:"code"`
	Params i18n.Params `json:"params"`
	Reason string      `json:"reason"`
}

// ViewError is one rendered error for one locale. The identity fields
// (Field/Code/Focus) stay stable across locales; only Message changes.
type ViewError struct {
	ID         string      `json:"id"`
	Field      FieldKey    `json:"field"`
	Code       i18n.Code   `json:"code"`
	Params     i18n.Params `json:"params,omitempty"`
	Severity   Severity    `json:"severity"`
	Message    string      `json:"message"`
	Focus      string      `json:"focus"`
	Order      int         `json:"order"`
	Unknown    bool        `json:"unknownCode,omitempty"`
	Missing    []string    `json:"missingParams,omitempty"`
	Diagnostic *Diagnostic `json:"diagnostic,omitempty"`
}

// FieldView is the merged presentation of all errors sharing one field.
type FieldView struct {
	Field       FieldKey    `json:"field"`
	Label       string      `json:"label"`
	ElementID   string      `json:"elementId"`
	Focus       string      `json:"focus"`
	Severity    Severity    `json:"severity"`
	PrimaryID   string      `json:"primaryId"`
	PrimaryCode i18n.Code   `json:"primaryCode"`
	Message     string      `json:"message"`
	Errors      []ViewError `json:"errors"`
	Count       int         `json:"count"`
	HasError    bool        `json:"hasError"`
}

// Summary is the form-level aggregate, with a localized headline message.
type Summary struct {
	TotalErrors   int    `json:"totalErrors"`
	FieldCount    int    `json:"fieldCount"`
	CriticalCount int    `json:"criticalCount"`
	UnknownCount  int    `json:"unknownCodeCount"`
	Message       string `json:"message"`
}

// FocusInfo identifies the single field that should receive focus. Its
// selector is locale-independent.
type FocusInfo struct {
	Field     FieldKey `json:"field"`
	Selector  string   `json:"selector"`
	ElementID string   `json:"elementId"`
	Message   string   `json:"message,omitempty"`
}

// Presentation is the locale-specific view model returned by the presenter.
type Presentation struct {
	Locale         string       `json:"locale"`
	CatalogVersion string       `json:"catalogVersion,omitempty"`
	Fields         []FieldView  `json:"fields"`
	Order          []FieldKey   `json:"order"`
	Focus          *FocusInfo   `json:"focus,omitempty"`
	Summary        Summary      `json:"summary"`
	Diagnostics    []Diagnostic `json:"diagnostics"`
}

// FieldViewByKey returns the field view for key, or nil.
func (p *Presentation) FieldViewByKey(key FieldKey) *FieldView {
	if p == nil {
		return nil
	}
	for i := range p.Fields {
		if p.Fields[i].Field == key {
			return &p.Fields[i]
		}
	}
	return nil
}
