package form

import (
	"fmt"
	"strings"
)

// DiagnosticLevel classifies analysis findings.
type DiagnosticLevel string

const (
	LevelError   DiagnosticLevel = "error"
	LevelWarning DiagnosticLevel = "warning"
)

// Diagnostic is one analysis finding. Blocking findings prevent simulation.
type Diagnostic struct {
	Level    DiagnosticLevel `json:"level"`
	Code     string          `json:"code"`
	Message  string          `json:"message"`
	RuleID   string          `json:"ruleId,omitempty"`
	FieldID  string          `json:"fieldId,omitempty"`
	StepID   string          `json:"stepId,omitempty"`
	Cycle    []string        `json:"cycle,omitempty"`
	Blocking bool            `json:"blocking"`
}

// edge is one directed dependency in the shared graph.
type edge struct {
	from   string
	to     string
	ruleID string
	kind   RuleKind
}

// Graph is the single field dependency graph shared by visibility, required,
// validation and jump rules. Field nodes are "field:<id>", step nodes are
// "step:<id>" and jump pseudo-nodes are "jump:<stepId>".
type Graph struct {
	def *FormDef

	nodes map[string]bool
	edges []edge
	out   map[string][]edge
	// cycleOut excludes default step-to-step navigation edges so legitimate
	// screen loops (e.g. a jump back to step 1) are not flagged as rule
	// cycles; rule cycles are field/jump dependency cycles only.
	cycleOut map[string][]edge

	// affectedRules maps a changed field to every rule that reads it.
	affectedRules map[string][]string
	rulesByField  map[string][]Rule
	jumpsByStep   map[string][]Rule
}

func fieldNode(id string) string { return "field:" + id }
func stepNode(id string) string  { return "step:" + id }
func jumpNode(id string) string  { return "jump:" + id }

// BuildGraph validates references and constructs the shared dependency graph.
// Structural problems are returned as diagnostics; graph construction still
// completes so the caller can report every issue at once.
func BuildGraph(d *FormDef) (*Graph, []Diagnostic) {
	g := &Graph{
		def:           d,
		nodes:         map[string]bool{},
		out:           map[string][]edge{},
		cycleOut:      map[string][]edge{},
		affectedRules: map[string][]string{},
		rulesByField:  map[string][]Rule{},
		jumpsByStep:   map[string][]Rule{},
	}
	var diags []Diagnostic

	fieldSet := map[string]bool{}
	stepSet := map[string]bool{}
	for _, s := range d.Steps {
		stepSet[s.ID] = true
		g.addNode(stepNode(s.ID))
	}
	for _, f := range d.Fields {
		if f.ID == "" {
			diags = append(diags, bad("field with empty id in step "+f.StepID, "", f.StepID))
			continue
		}
		if fieldSet[f.ID] {
			diags = append(diags, bad(fmt.Sprintf("duplicate field id %q", f.ID), "", f.StepID))
		}
		fieldSet[f.ID] = true
		g.addNode(fieldNode(f.ID))
		if !stepSet[f.StepID] {
			diags = append(diags, bad(fmt.Sprintf("field %q references unknown step %q", f.ID, f.StepID), "", f.StepID))
		}
		// Ownership edge: a step reaches the fields it contains.
		g.addEdge(stepNode(f.StepID), fieldNode(f.ID), "", RuleVisible)
	}

	ruleIDs := map[string]bool{}
	for _, r := range d.Rules {
		if r.ID == "" || ruleIDs[r.ID] {
			diags = append(diags, bad(fmt.Sprintf("rule %q has empty or duplicate id", r.ID), r.ID, r.StepID))
		}
		ruleIDs[r.ID] = true
		for _, ref := range Refs(r.When) {
			if !fieldSet[ref] {
				diags = append(diags, bad(fmt.Sprintf("rule %q references unknown field %q", r.ID, ref), r.ID, r.StepID))
			}
			g.affectedRules[ref] = append(g.affectedRules[ref], r.ID)
		}
		g.indexRule(r, fieldSet, stepSet, &diags)
	}

	for _, s := range d.Steps {
		if s.NextStepID != "" {
			if !stepSet[s.NextStepID] {
				diags = append(diags, bad(fmt.Sprintf("step %q points to unknown next step %q", s.ID, s.NextStepID), "", s.ID))
				continue
			}
			e := edge{from: stepNode(s.ID), to: stepNode(s.NextStepID), kind: RuleJump}
			g.edges = append(g.edges, e)
			g.out[e.from] = append(g.out[e.from], e)
		}
	}

	if cycle := g.detectCycle(); cycle != nil {
		diags = append(diags, Diagnostic{
			Level:    LevelError,
			Code:     "rule_cycle",
			Message:  "dependency cycle detected: " + strings.Join(cycle, " -> "),
			Cycle:    cycle,
			Blocking: true,
		})
	}
	return g, diags
}

func (g *Graph) indexRule(r Rule, fields, steps map[string]bool, diags *[]Diagnostic) {
	switch r.Kind {
	case RuleVisible, RuleRequired, RuleValidate:
		if !fields[r.FieldID] {
			*diags = append(*diags, bad(fmt.Sprintf("rule %q targets unknown field %q", r.ID, r.FieldID), r.ID, r.StepID))
			return
		}
		g.rulesByField[r.FieldID] = append(g.rulesByField[r.FieldID], r)
		for _, ref := range Refs(r.When) {
			// A rule reading its own target field (e.g. "age must be in
			// range") is a self-check, not a dependency cycle.
			if ref == r.FieldID {
				continue
			}
			g.addEdge(fieldNode(ref), fieldNode(r.FieldID), r.ID, r.Kind)
		}
	case RuleJump:
		if !steps[r.StepID] {
			*diags = append(*diags, bad(fmt.Sprintf("jump rule %q on unknown step %q", r.ID, r.StepID), r.ID, r.StepID))
			return
		}
		if !steps[r.ToStepID] {
			*diags = append(*diags, bad(fmt.Sprintf("jump rule %q targets unknown step %q", r.ID, r.ToStepID), r.ID, r.StepID))
			return
		}
		g.jumpsByStep[r.StepID] = append(g.jumpsByStep[r.StepID], r)
		g.addNode(jumpNode(r.StepID))
		for _, ref := range Refs(r.When) {
			g.addEdge(fieldNode(ref), jumpNode(r.StepID), r.ID, RuleJump)
		}
		g.addEdge(jumpNode(r.StepID), stepNode(r.ToStepID), r.ID, RuleJump)
	default:
		*diags = append(*diags, bad(fmt.Sprintf("rule %q has unknown kind %q", r.ID, r.Kind), r.ID, r.StepID))
	}
}

func (g *Graph) addNode(n string) { g.nodes[n] = true }

func (g *Graph) addEdge(from, to, ruleID string, kind RuleKind) {
	g.addNode(from)
	g.addNode(to)
	e := edge{from: from, to: to, ruleID: ruleID, kind: kind}
	g.edges = append(g.edges, e)
	g.out[from] = append(g.out[from], e)
	g.cycleOut[from] = append(g.cycleOut[from], e)
}

// detectCycle runs an iterative DFS, returning the first cycle path found.
func (g *Graph) detectCycle() []string {
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := map[string]int{}
	stack := []string{}
	onStack := map[string]bool{}

	var visit func(string) []string
	visit = func(n string) []string {
		color[n] = gray
		stack = append(stack, n)
		onStack[n] = true
		for _, e := range g.cycleOut[n] {
			switch color[e.to] {
			case white:
				if cyc := visit(e.to); cyc != nil {
					return cyc
				}
			case gray:
				if onStack[e.to] {
					for i, x := range stack {
						if x == e.to {
							return append(append([]string{}, stack[i:]...), e.to)
						}
					}
				}
			}
		}
		color[n] = black
		stack = stack[:len(stack)-1]
		onStack[n] = false
		return nil
	}

	for n := range g.nodes {
		if color[n] == white {
			if cyc := visit(n); cyc != nil {
				return cyc
			}
		}
	}
	return nil
}

// AffectedRules returns the rules that read the given field, which is the
// exact rule set recomputed when that field changes.
func (g *Graph) AffectedRules(fieldID string) []string {
	return append([]string{}, g.affectedRules[fieldID]...)
}

func bad(msg, ruleID, stepID string) Diagnostic {
	return Diagnostic{Level: LevelError, Code: "invalid_structure", Message: msg,
		RuleID: ruleID, StepID: stepID, Blocking: true}
}
