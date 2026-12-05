package plural

import "fmt"

// RuleHit records one rule that matched a candidate.
type RuleHit struct {
	Category   string `json:"category"`
	Priority   int    `json:"priority"`
	RuleSource string `json:"ruleSource"`
	Match      Match  `json:"match"`
}

// CandidateResult is the evaluated matrix row.
type CandidateResult struct {
	Candidate     Candidate `json:"candidate"`
	Effective     string    `json:"effectiveCategory"`
	FallbackOther bool      `json:"fallbackOther"`
	Hits          []RuleHit `json:"hits"`
	MultiMatched  bool      `json:"multiMatched"`
	DiagnosticIDs []string  `json:"diagnosticIds"`
}

// DiagnosticType separates the two required diagnoses so they are never
// merged into one list.
const (
	DiagMissingCategory = "missing_category"
	DiagDuplicateRule   = "duplicate_rule"
)

// Diagnostic is an actionable finding. Missing-category and duplicate-rule
// diagnoses carry distinct types and live in separate queues.
type Diagnostic struct {
	ID       string    `json:"id"`
	Type     string    `json:"type"`
	Severity string    `json:"severity"` // error | warning
	Title    string    `json:"title"`
	Detail   string    `json:"detail"`
	Category string    `json:"category,omitempty"`
	Input    string    `json:"input,omitempty"`
	Evidence []RuleHit `json:"evidence,omitempty"`
	Resolved bool      `json:"resolved"`
}

// Matrix is the full versioned output for one language.
type Matrix struct {
	Language     string            `json:"language"`
	LanguageName string            `json:"languageName"`
	Defined      []string          `json:"definedCategories"`
	Missing      []string          `json:"missingCategories"`
	Rows         []CandidateResult `json:"rows"`
	Diagnostics  []Diagnostic      `json:"diagnostics"`
	GroupSummary map[string]int    `json:"groupSummary"`
}

// BuildMatrix evaluates every candidate against every rule, records all hits
// (with CLDR first-match-wins priority) and produces the two independent
// diagnostic queues.
func BuildMatrix(lang *Language) *Matrix {
	candidates := BuildCandidates(lang)
	matrix := &Matrix{
		Language:     lang.Tag,
		LanguageName: lang.Name,
		GroupSummary: map[string]int{},
	}

	defined := map[string]bool{}
	for _, cr := range lang.Rules {
		defined[cr.Category] = true
		matrix.Defined = append(matrix.Defined, cr.Category)
	}
	for _, cat := range AllCategories {
		if !defined[cat] {
			matrix.Missing = append(matrix.Missing, cat)
			severity := "warning"
			if cat == "other" {
				severity = "error"
			}
			matrix.Diagnostics = append(matrix.Diagnostics, Diagnostic{
				ID:       "missing:" + lang.Tag + ":" + cat,
				Type:     DiagMissingCategory,
				Severity: severity,
				Title:    "missing plural category: " + cat,
				Detail: fmt.Sprintf(
					"language %s defines no explicit %q rule; inputs that no rule covers get undefined behavior",
					lang.Tag, cat),
				Category: cat,
			})
		}
	}

	for _, cand := range candidates {
		matrix.GroupSummary[cand.Group]++
		op, err := ParseDecimal(cand.Input)
		if err != nil {
			continue
		}
		row := CandidateResult{Candidate: cand}
		for priority, cr := range lang.Rules {
			if cr.rule == nil {
				continue // implicit "other" fallback, evaluated below
			}
			match := EvaluateRule(cr.rule, op)
			if match.Matched {
				row.Hits = append(row.Hits, RuleHit{
					Category:   cr.Category,
					Priority:   priority + 1,
					RuleSource: cr.Source,
					Match:      match,
				})
			}
		}

		switch len(row.Hits) {
		case 0:
			row.Effective = "other"
			row.FallbackOther = true
		case 1:
			row.Effective = row.Hits[0].Category
		default:
			row.MultiMatched = true
			row.Effective = row.Hits[0].Category
			id := "duplicate:" + lang.Tag + ":" + sanitize(cand.Input)
			row.DiagnosticIDs = append(row.DiagnosticIDs, id)
			matrix.Diagnostics = append(matrix.Diagnostics, Diagnostic{
				ID:       id,
				Type:     DiagDuplicateRule,
				Severity: "warning",
				Title:    "multiple plural rules match: " + cand.Input,
				Detail: fmt.Sprintf(
					"%d rules match %q; CLDR first-match-wins selects %q (priority %d)",
					len(row.Hits), cand.Input, row.Hits[0].Category, row.Hits[0].Priority),
				Input:    cand.Input,
				Evidence: row.Hits,
			})
		}
		matrix.Rows = append(matrix.Rows, row)
	}

	return matrix
}

// DiagnosticsByType partitions findings without merging the two diagnoses.
func (m *Matrix) DiagnosticsByType(typ string) []Diagnostic {
	var out []Diagnostic
	for _, d := range m.Diagnostics {
		if d.Type == typ {
			out = append(out, d)
		}
	}
	return out
}
