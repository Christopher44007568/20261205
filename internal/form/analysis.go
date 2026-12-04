package form

import "sort"

// UnreachableItem describes a step or field that can never become reachable.
type UnreachableItem struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	StepID string `json:"stepId,omitempty"`
	Reason string `json:"reason"`
}

// Analysis is the full static analysis report for a form definition.
type Analysis struct {
	Blocking        bool              `json:"blocking"`
	Diagnostics     []Diagnostic      `json:"diagnostics"`
	Unreachable     []UnreachableItem `json:"unreachable"`
	DependencyEdges []DependencyEdge  `json:"dependencyEdges"`
}

// DependencyEdge is one edge of the shared graph, exposed for the UI.
type DependencyEdge struct {
	From   string   `json:"from"`
	To     string   `json:"to"`
	RuleID string   `json:"ruleId,omitempty"`
	Kind   RuleKind `json:"kind"`
}

// Analyze builds the shared dependency graph and runs every static check.
// When the report is blocking the caller must refuse to start simulation.
func Analyze(d *FormDef) *Analysis {
	g, diags := BuildGraph(d)
	report := &Analysis{Diagnostics: diags}
	for _, e := range g.edges {
		report.DependencyEdges = append(report.DependencyEdges, DependencyEdge{
			From: e.from, To: e.to, RuleID: e.ruleID, Kind: e.kind,
		})
	}
	for _, dg := range diags {
		if dg.Blocking {
			report.Blocking = true
		}
	}

	solver := NewSolver(d)
	report.detectContradictions(g, solver)
	report.detectUnreachable(d, g, solver)

	for _, dg := range report.Diagnostics {
		if dg.Blocking {
			report.Blocking = true
		}
	}
	sort.SliceStable(report.Unreachable, func(i, j int) bool {
		if report.Unreachable[i].Kind != report.Unreachable[j].Kind {
			return report.Unreachable[i].Kind < report.Unreachable[j].Kind
		}
		return report.Unreachable[i].ID < report.Unreachable[j].ID
	})
	return report
}

// detectContradictions finds rules on the same field whose simultaneously
// satisfiable conditions demand incompatible visibility or required outcomes.
func (a *Analysis) detectContradictions(g *Graph, solver *Solver) {
	for fieldID, rules := range g.rulesByField {
		var effective []Rule
		for _, r := range rules {
			if r.Kind != RuleVisible && r.Kind != RuleRequired {
				continue
			}
			if solver.Unsat(r.When) {
				a.Diagnostics = append(a.Diagnostics, Diagnostic{
					Level: LevelWarning, Code: "dead_rule",
					Message: "rule " + r.ID + " can never fire",
					RuleID:  r.ID, FieldID: fieldID, Blocking: false,
				})
				continue
			}
			effective = append(effective, r)
		}
		for i := 0; i < len(effective); i++ {
			for j := i + 1; j < len(effective); j++ {
				r1, r2 := effective[i], effective[j]
				if r1.Kind != r2.Kind {
					continue
				}
				// Contradiction 1: same demanded outcome under mutually
				// exclusive conditions (the outcome can never take effect).
				sameValueClash := r1.Value == r2.Value && solver.Contradicts(r1.When, r2.When)
				// Contradiction 2: opposite outcomes under conditions that
				// overlap, so one assignment forces both states.
				oppositeValueClash := r1.Value != r2.Value &&
					solver.Satisfiable(And(r1.When, r2.When)) == SatYes
				if sameValueClash || oppositeValueClash {
					a.Diagnostics = append(a.Diagnostics, Diagnostic{
						Level: LevelError, Code: "contradictory_rules",
						Message: "rules " + r1.ID + " and " + r2.ID +
							" demand " + string(r1.Kind) + "=" +
							boolText(r1.Value) + " vs " + boolText(r2.Value) +
							" under conflicting conditions for field " + fieldID,
						RuleID: r1.ID, FieldID: fieldID, Blocking: true,
					})
				}
			}
		}
	}
}

func boolText(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// detectUnreachable marks steps not reachable through default/jump edges and
// fields that are permanently hidden by their visibility rules.
func (a *Analysis) detectUnreachable(d *FormDef, g *Graph, solver *Solver) {
	if len(d.Steps) == 0 {
		return
	}
	entry := d.Steps[0].ID
	reachableSteps := map[string]bool{entry: true}
	queue := []string{entry}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		next := map[string]bool{}
		if step := d.Step(cur); step != nil && step.NextStepID != "" {
			next[step.NextStepID] = true
		}
		for _, j := range g.jumpsByStep[cur] {
			next[j.ToStepID] = true
		}
		for id := range next {
			if !reachableSteps[id] {
				reachableSteps[id] = true
				queue = append(queue, id)
			}
		}
	}
	for _, s := range d.Steps {
		if !reachableSteps[s.ID] {
			a.Unreachable = append(a.Unreachable, UnreachableItem{
				Kind: "step", ID: s.ID, StepID: s.ID,
				Reason: "no default or jump edge reaches this step",
			})
		}
	}

	for _, f := range d.Fields {
		if !reachableSteps[f.StepID] {
			a.Unreachable = append(a.Unreachable, UnreachableItem{
				Kind: "field", ID: f.ID, StepID: f.StepID,
				Reason: "its step is unreachable",
			})
			continue
		}
		if hidden := permanentlyHidden(f.ID, g.rulesByField[f.ID], solver); hidden != "" {
			a.Unreachable = append(a.Unreachable, UnreachableItem{
				Kind: "field", ID: f.ID, StepID: f.StepID, Reason: hidden,
			})
		}
	}
}

// permanentlyHidden returns a reason when no assignment can make the field
// visible: either a visible:false rule always fires, or every visible:true
// rule has an impossible condition while the default is hidden.
func permanentlyHidden(fieldID string, rules []Rule, solver *Solver) string {
	var hideRules, showRules []Rule
	for _, r := range rules {
		if r.Kind != RuleVisible {
			continue
		}
		if r.Value {
			showRules = append(showRules, r)
		} else {
			hideRules = append(hideRules, r)
		}
	}
	for _, r := range hideRules {
		if r.When == nil || solver.Unsat(Not(r.When)) {
			return "visibility rule " + r.ID + " always hides this field"
		}
	}
	if len(showRules) > 0 {
		anyShow := false
		for _, r := range showRules {
			if solver.Satisfiable(r.When) != SatNo {
				anyShow = true
			}
		}
		if !anyShow {
			return "every visibility rule that could show this field has an impossible condition"
		}
	}
	return ""
}
