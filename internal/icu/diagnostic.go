package icu

import "sort"

// Severity marks whether a diagnostic blocks rendering.
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// Kind enumerates the separately reported problem classes.
type Kind string

const (
	KindSyntax        Kind = "syntax"
	KindMissingVar    Kind = "missing_variable"
	KindExtraVar      Kind = "extra_variable"
	KindMissingPlural Kind = "missing_plural_branch"
	KindMissingSelect Kind = "missing_select_branch"
)

// Diagnostic is a single validation finding. It is keyed so the UI can group
// missing variables, extra variables and branch omissions separately.
type Diagnostic struct {
	Kind     Kind     `json:"kind"`
	Severity Severity `json:"severity"`
	Message  string   `json:"message"`
	Name     string   `json:"name,omitempty"`
	Selector string   `json:"selector,omitempty"`
	Pos      int      `json:"pos,omitempty"`
	Path     []int    `json:"path,omitempty"`
}

// ValidationResult is the per-key validation outcome.
type ValidationResult struct {
	Valid       bool         `json:"valid"`
	Diagnostics []Diagnostic `json:"diagnostics"`
	Variables   []string     `json:"variables"`
}

// Validate parses and checks one ICU message against the supplied parameter
// names and locale. Syntax errors short-circuit; other checks always run over
// the whole (nested) tree so every problem is reported at once.
func Validate(src, locale string, params []string) ValidationResult {
	nodes, err := Parse(src)
	if err != nil {
		pe, _ := err.(Error)
		return ValidationResult{
			Valid: false,
			Diagnostics: []Diagnostic{{
				Kind: KindSyntax, Severity: SeverityError,
				Message: pe.Message, Pos: pe.Pos,
			}},
		}
	}
	provided := map[string]bool{}
	for _, name := range params {
		provided[name] = true
	}
	used := map[string]bool{}
	var diags []Diagnostic
	var check func(ns []Node, path []int)
	check = func(ns []Node, path []int) {
		for _, node := range ns {
			switch node.Kind {
			case KindVar:
				used[node.Name] = true
				if !provided[node.Name] {
					diags = append(diags, Diagnostic{
						Kind: KindMissingVar, Severity: SeverityError,
						Message: "missing variable: " + node.Name,
						Name:    node.Name, Pos: node.Pos, Path: append([]int(nil), path...),
					})
				}
			case KindPlural:
				used[node.Name] = true
				if !provided[node.Name] {
					diags = append(diags, Diagnostic{
						Kind: KindMissingVar, Severity: SeverityError,
						Message: "missing variable: " + node.Name,
						Name:    node.Name, Pos: node.Pos, Path: append([]int(nil), path...),
					})
				}
				diags = append(diags, missingPlural(node, locale, path)...)
			case KindSelect:
				used[node.Name] = true
				if !provided[node.Name] {
					diags = append(diags, Diagnostic{
						Kind: KindMissingVar, Severity: SeverityError,
						Message: "missing variable: " + node.Name,
						Name:    node.Name, Pos: node.Pos, Path: append([]int(nil), path...),
					})
				}
				diags = append(diags, missingSelect(node, path)...)
			}
			if len(node.Options) > 0 {
				for i, opt := range node.Options {
					check(opt.Nodes, append(append([]int(nil), path...), i))
				}
			}
		}
	}
	check(nodes, nil)
	for name := range provided {
		if !used[name] {
			diags = append(diags, Diagnostic{
				Kind: KindExtraVar, Severity: SeverityWarning,
				Message: "extra variable not used in message: " + name, Name: name,
			})
		}
	}
	sort.SliceStable(diags, func(i, j int) bool {
		if diags[i].Kind != diags[j].Kind {
			return diags[i].Kind < diags[j].Kind
		}
		return diags[i].Pos < diags[j].Pos
	})
	names := make([]string, 0, len(used))
	for name := range used {
		names = append(names, name)
	}
	sort.Strings(names)
	valid := true
	for _, d := range diags {
		if d.Severity == SeverityError {
			valid = false
		}
	}
	if diags == nil {
		diags = []Diagnostic{}
	}
	return ValidationResult{Valid: valid, Diagnostics: diags, Variables: names}
}
