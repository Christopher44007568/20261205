package icu

func missingPlural(node Node, locale string, path []int) []Diagnostic {
	keyword := map[string]bool{}
	exact := map[string]bool{}
	for _, opt := range node.Options {
		if len(opt.Selector) > 0 && opt.Selector[0] == '=' {
			exact[opt.Selector] = true
		} else {
			keyword[opt.Selector] = true
		}
	}
	var diags []Diagnostic
	for _, cat := range RequiredPluralCategories(locale) {
		if keyword[cat] {
			continue
		}
		// An exact =1 branch can satisfy the "one" category at runtime, but
		// keyword branches are still reported separately when absent.
		msg := "missing plural branch: " + cat
		if cat == "one" && exact["=1"] {
			msg = "missing plural keyword branch 'one' (only exact =1 present)"
		}
		diags = append(diags, Diagnostic{
			Kind: KindMissingPlural, Severity: SeverityError,
			Message: msg, Name: node.Name, Selector: cat,
			Pos: node.Pos, Path: append([]int(nil), path...),
		})
	}
	return diags
}

func missingSelect(node Node, path []int) []Diagnostic {
	hasOther := false
	for _, opt := range node.Options {
		if opt.Selector == "other" {
			hasOther = true
			break
		}
	}
	if hasOther {
		return nil
	}
	return []Diagnostic{{
		Kind: KindMissingSelect, Severity: SeverityError,
		Message: "select argument requires an 'other' branch",
		Name:    node.Name, Selector: "other", Pos: node.Pos,
		Path: append([]int(nil), path...),
	}}
}
