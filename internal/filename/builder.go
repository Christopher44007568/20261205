package filename

import (
	"fmt"
	"strings"
)

// DocType maps a business document type to its file extension.
type DocType struct {
	// ID is the stable machine key (for example "contract").
	ID string `json:"id"`
	// Label is the default human-readable English label.
	Label string `json:"label"`
	// Ext includes the leading dot.
	Ext string `json:"ext"`
}

// KnownDocTypes is the catalog the service and demo page share.
var KnownDocTypes = map[string]DocType{
	"contract":     {ID: "contract", Label: "Contract", Ext: ".pdf"},
	"report":       {ID: "report", Label: "Report", Ext: ".pdf"},
	"invoice":      {ID: "invoice", Label: "Invoice", Ext: ".pdf"},
	"specsheet":    {ID: "specsheet", Label: "SpecSheet", Ext: ".docx"},
	"datasheet":    {ID: "datasheet", Label: "Datasheet", Ext: ".xlsx"},
	"presentation": {ID: "presentation", Label: "Slides", Ext: ".pptx"},
}

// Language carries the BCP-47 code and the native label used inside names.
type Language struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

// KnownLanguages covers LTR and RTL locales used by the demo scenarios.
var KnownLanguages = map[string]Language{
	"en":    {Code: "en", Label: "EN"},
	"zh-CN": {Code: "zh-CN", Label: "zh-CN"},
	"ar":    {Code: "ar", Label: "ar"},
	"he":    {Code: "he", Label: "he"},
	"ja":    {Code: "ja", Label: "ja"},
	"de":    {Code: "de", Label: "de"},
}

// Input is everything the generator needs to plan a download name.
type Input struct {
	// Title is the document's human-readable, possibly multilingual title.
	Title string `json:"title"`
	// LanguageCode selects the language label; unknown codes fall back to "en".
	LanguageCode string `json:"languageCode"`
	// DocTypeID selects the extension and type label; unknown types fall back
	// to a generic ".bin" document.
	DocTypeID string `json:"docTypeId"`
	// Version is the document version label, for example "v2.1" or "2024.03".
	Version string `json:"version"`
	// Date is the download date in YYYYMMDD form.
	Date string `json:"date"`
	// Sequence is the stable, per-(document,version,date) 1-based counter.
	// 1 means the first download of the day and renders without a suffix.
	Sequence int `json:"sequence"`
	// Platform chooses the target rule set; empty means portable.
	Platform Platform `json:"platform"`
}

// Result is a fully planned, safe file name with the rationale behind it.
type Result struct {
	// FileName is the final single path component, including extension.
	FileName string `json:"fileName"`
	// BaseName is the stem before the extension, after sanitization.
	BaseName string `json:"baseName"`
	Ext      string `json:"ext"`
	// Warnings aggregates warnings emitted while sanitizing each component.
	Warnings []string `json:"warnings"`
	// Rule is the platform profile that was applied.
	Rule Rule `json:"rule"`
}

func sanitized(raw string, rule Rule, warnings *[]string) string {
	out := SanitizeComponent(raw, rule)
	*warnings = append(*warnings, out.Warnings...)
	return out.Name
}

func sequenceSuffix(seq int) string {
	if seq <= 1 {
		return ""
	}
	return fmt.Sprintf("_%02d", seq)
}

// Build produces a safe file name. Every user-controlled component is
// sanitized independently before being joined with "_", so delimiters can
// never be injected through a title, version or language label.
func Build(in Input) Result {
	platform := in.Platform
	if platform == "" {
		platform = PlatformPortable
	}
	rule := Rules(platform)
	var warnings []string

	lang, ok := KnownLanguages[in.LanguageCode]
	if !ok {
		lang = KnownLanguages["en"]
		warnings = append(warnings, "unknown_language_fallback_en")
	}
	docType, ok := KnownDocTypes[in.DocTypeID]
	if !ok {
		docType = DocType{ID: in.DocTypeID, Label: "Document", Ext: ".bin"}
		warnings = append(warnings, "unknown_doctype_fallback_bin")
	}

	title := sanitized(in.Title, rule, &warnings)
	typeLabel := sanitized(docType.Label, rule, &warnings)
	langLabel := sanitized(lang.Label, rule, &warnings)
	version := sanitized(in.Version, rule, &warnings)
	date := sanitized(in.Date, rule, &warnings)

	parts := []string{title, typeLabel, langLabel, version, date}
	stem := strings.Join(parts, "_") + sequenceSuffix(in.Sequence)

	// The assembled stem is re-sanitized and length-limited as a whole while
	// preserving room for the extension.
	extRule := rule
	if extRule.MaxRunes > 0 {
		extRule.MaxRunes -= len([]rune(docType.Ext))
	}
	if extRule.MaxBytes > 0 {
		extRule.MaxBytes -= len(docType.Ext)
	}
	stemResult := SanitizeComponent(stem, extRule)
	warnings = append(warnings, stemResult.Warnings...)

	return Result{
		FileName: stemResult.Name + docType.Ext,
		BaseName: stemResult.Name,
		Ext:      docType.Ext,
		Warnings: dedupeWarnings(warnings),
		Rule:     rule,
	}
}

func dedupeWarnings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, warning := range in {
		if !seen[warning] {
			seen[warning] = true
			out = append(out, warning)
		}
	}
	return out
}

// Candidate returns an alternative stem sharing the same metadata but carrying
// an explicit candidate tag, used when the preferred name already exists.
func Candidate(in Input, candidateNo int) Result {
	clone := in
	// Candidates never carry the ordinary sequence suffix; use a tag instead.
	clone.Sequence = 1
	preferred := Build(clone)
	rule := Rules(clone.Platform)
	var warnings []string
	tag := sanitized(fmt.Sprintf("alt%d", candidateNo), rule, &warnings)
	stem := preferred.BaseName + "_" + tag
	stemResult := SanitizeComponent(stem, rule)
	warnings = append(warnings, stemResult.Warnings...)
	warnings = append(warnings, preferred.Warnings...)
	return Result{
		FileName: stemResult.Name + preferred.Ext,
		BaseName: stemResult.Name,
		Ext:      preferred.Ext,
		Warnings: dedupeWarnings(warnings),
		Rule:     rule,
	}
}
