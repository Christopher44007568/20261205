// Package convert computes field capabilities per format, loss reports for
// planned conversions, and field-by-field round-trip diffs.
package convert

import (
	"fmt"
	"sort"

	"i18nconv/internal/formats"
	"i18nconv/internal/model"
)

// capabilities maps format -> field -> supported.
var capabilities = map[string]map[string]bool{
	formats.PO: {
		model.FieldContext:           true,
		model.FieldPlural:            true,
		model.FieldTranslatorComment: true,
		model.FieldExtractedComment:  true,
		model.FieldReference:         true,
		model.FieldFlag:              true,
	},
	formats.JSON: {
		model.FieldContext:           true,
		model.FieldPlural:            true,
		model.FieldTranslatorComment: false,
		model.FieldExtractedComment:  false,
		model.FieldReference:         false,
		model.FieldFlag:              false,
	},
	formats.CSV: {
		model.FieldContext:           true,
		model.FieldPlural:            true,
		model.FieldTranslatorComment: true,
		model.FieldExtractedComment:  false,
		model.FieldReference:         false,
		model.FieldFlag:              false,
	},
}

// Matrix is the field capability matrix across all formats.
type Matrix struct {
	Fields  []string            `json:"fields"`
	Formats []string            `json:"formats"`
	Support map[string][]string `json:"support"` // format -> supported fields
}

// CapabilityMatrix returns the full matrix. It is built before any
// conversion so callers can see upfront what a target format can express.
func CapabilityMatrix() Matrix {
	m := Matrix{
		Fields:  append([]string(nil), model.AllFields...),
		Formats: append([]string(nil), formats.Names...),
		Support: map[string][]string{},
	}
	for _, f := range m.Formats {
		for _, field := range m.Fields {
			if Supports(f, field) {
				m.Support[f] = append(m.Support[f], field)
			}
		}
	}
	return m
}

// Supports reports whether a format can express a field.
func Supports(format, field string) bool {
	return capabilities[format][field]
}

// LossItem describes one piece of content that the target format cannot
// express and that would be dropped by a conversion.
type LossItem struct {
	EntryKey string   `json:"entry_key"`
	Field    string   `json:"field"`
	Values   []string `json:"values"`
	Reason   string   `json:"reason"`
}

// LossReport lists every field value that a conversion would drop.
type LossReport struct {
	SourceFormat string     `json:"source_format"`
	TargetFormat string     `json:"target_format"`
	Items        []LossItem `json:"items"`
}

// Empty reports whether the conversion is lossless.
func (r LossReport) Empty() bool { return len(r.Items) == 0 }

// PlanLoss computes the loss report for converting res into targetFormat.
// Every populated field the target cannot express becomes an explicit item;
// nothing is silently discarded.
func PlanLoss(res *model.Resource, targetFormat string) LossReport {
	report := LossReport{
		SourceFormat: res.Format,
		TargetFormat: targetFormat,
	}
	for _, e := range res.Entries {
		for _, field := range model.AllFields {
			if Supports(targetFormat, field) {
				continue
			}
			values := e.FieldValue(field)
			if len(values) == 0 {
				continue
			}
			report.Items = append(report.Items, LossItem{
				EntryKey: displayKey(e),
				Field:    field,
				Values:   values,
				Reason:   fmt.Sprintf("format %q has no %s support", targetFormat, field),
			})
		}
	}
	return report
}

func displayKey(e model.Entry) string {
	if e.Context == "" {
		return e.ID
	}
	return e.Context + "/" + e.ID
}

// FieldDiff describes one field-level mismatch between two entries.
type FieldDiff struct {
	EntryKey string `json:"entry_key"`
	Field    string `json:"field"`
	Before   string `json:"before"`
	After    string `json:"after"`
}

// RoundTripReport is the result of converting a resource to a target format
// and back, then comparing field by field.
type RoundTripReport struct {
	SourceFormat  string      `json:"source_format"`
	TargetFormat  string      `json:"target_format"`
	Loss          LossReport  `json:"loss"`
	MissingAfter  []string    `json:"missing_after"`
	AddedAfter    []string    `json:"added_after"`
	FieldDiffs    []FieldDiff `json:"field_diffs"`
	ExpressibleOK bool        `json:"expressible_ok"`
}

// RoundTrip converts res to targetFormat and back, then verifies that every
// field expressible in both formats survived unchanged. Content lost because
// the target format cannot express it appears in Loss; unexpected changes to
// expressible fields appear in FieldDiffs so lost fields can be located.
func RoundTrip(res *model.Resource, targetFormat string) (*RoundTripReport, error) {
	loss := PlanLoss(res, targetFormat)

	serialized, err := formats.Serialize(targetFormat, res)
	if err != nil {
		return nil, fmt.Errorf("round-trip serialize: %w", err)
	}
	back, err := formats.Parse(targetFormat, serialized)
	if err != nil {
		return nil, fmt.Errorf("round-trip re-parse: %w", err)
	}

	report := &RoundTripReport{
		SourceFormat: res.Format,
		TargetFormat: targetFormat,
		Loss:         loss,
	}

	before := res.Index()
	after := back.Index()

	keys := make([]string, 0, len(before))
	for k := range before {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	ok := true
	for _, k := range keys {
		a, found := after[k]
		if !found {
			report.MissingAfter = append(report.MissingAfter, displayKey(before[k]))
			ok = false
			continue
		}
		for _, field := range model.AllFields {
			if !Supports(targetFormat, field) {
				continue // expected loss, already in the loss report
			}
			bv := joinVals(before[k].FieldValue(field))
			av := joinVals(a.FieldValue(field))
			if bv != av {
				report.FieldDiffs = append(report.FieldDiffs, FieldDiff{
					EntryKey: displayKey(before[k]),
					Field:    field,
					Before:   bv,
					After:    av,
				})
				ok = false
			}
		}
		// Singular translation is always expressible.
		if before[k].Singular != a.Singular {
			report.FieldDiffs = append(report.FieldDiffs, FieldDiff{
				EntryKey: displayKey(before[k]),
				Field:    "singular",
				Before:   before[k].Singular,
				After:    a.Singular,
			})
			ok = false
		}
	}
	for k := range after {
		if _, found := before[k]; !found {
			report.AddedAfter = append(report.AddedAfter, displayKey(after[k]))
			ok = false
		}
	}
	sort.Strings(report.MissingAfter)
	sort.Strings(report.AddedAfter)
	report.ExpressibleOK = ok
	return report, nil
}

func joinVals(v []string) string {
	out := ""
	for i, s := range v {
		if i > 0 {
			out += "\n"
		}
		out += s
	}
	return out
}
