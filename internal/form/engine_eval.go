package form

import (
	"reflect"
	"sort"
)

// evalFieldRules recomputes visibility, required state and validation for the
// given fields using the current values.
func (e *Engine) evalFieldRules(ids []string) {
	for _, id := range ids {
		rt := e.fields[id]
		visible := true
		required := false
		var errs []string
		for _, r := range e.graph.rulesByField[id] {
			fires, err := Eval(r.When, e.values)
			if err != nil {
				continue
			}
			if !fires {
				continue
			}
			switch r.Kind {
			case RuleVisible:
				visible = r.Value
			case RuleRequired:
				required = r.Value
			case RuleValidate:
				if msg := e.checkValidation(r, id); msg != "" {
					errs = append(errs, msg)
				}
			}
		}
		rt.Visible = visible
		rt.Required = required
		if e.touched[id] {
			rt.Errors = errs
		} else {
			rt.Errors = nil
		}
	}
}

func (e *Engine) checkValidation(r Rule, fieldID string) string {
	if r.Message != "" {
		return r.Message
	}
	return "rule " + r.ID + " failed on field " + fieldID
}

// evalSteps recomputes reachability and jumps for every step, starting from
// the entry step and following the same graph used by static analysis.
func (e *Engine) evalSteps() {
	for _, st := range e.steps {
		st.Reachable = false
		st.JumpTo = ""
		st.FiredJumpRule = ""
	}
	entry := e.def.Steps[0].ID
	e.steps[entry].Reachable = true
	queue := []string{entry}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, next := range e.stepSuccessors(id) {
			if !e.steps[next].Reachable {
				e.steps[next].Reachable = true
				queue = append(queue, next)
			}
		}
	}
}

// evalStepsAfected limits step recomputation to the provided affected set.
// Reachability of unaffected steps was proven before and cannot change because
// only affected jump rules read the changed field.
func (e *Engine) evalStepsAffected(affected map[string]bool) {
	for id := range affected {
		if st, ok := e.steps[id]; ok {
			st.JumpTo = ""
			st.FiredJumpRule = ""
		}
	}
	// Re-derive reachability globally from the entry step; it remains cheap and
	// guarantees an affected jump cannot strand an already reachable step.
	e.evalSteps()
}

// stepSuccessors resolves the live successors of a step: its default next
// step plus the destination of every jump rule whose condition currently
// fires. The first firing jump is reported as the active jump.
func (e *Engine) stepSuccessors(id string) []string {
	next := map[string]bool{}
	st := e.def.Step(id)
	if st != nil && st.NextStepID != "" {
		next[st.NextStepID] = true
	}
	runtime := e.steps[id]
	rules := append([]Rule{}, e.graph.jumpsByStep[id]...)
	sort.SliceStable(rules, func(i, j int) bool { return rules[i].ID < rules[j].ID })
	for _, r := range rules {
		fires, err := Eval(r.When, e.values)
		if err != nil {
			continue
		}
		if fires {
			next[r.ToStepID] = true
			if runtime.JumpTo == "" {
				runtime.JumpTo = r.ToStepID
				runtime.FiredJumpRule = r.ID
			}
		}
	}
	out := make([]string, 0, len(next))
	for id := range next {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// reconcileHidden hides fields on unreachable steps and builds the runtime
// unreachable manifest. Manifest entries come and go live, while permanent
// findings stay flagged through static analysis.
func (e *Engine) reconcileHidden() {
	for _, rt := range e.fields {
		if st, ok := e.steps[rt.StepID]; ok && !st.Reachable {
			rt.Visible = false
		}
	}
	if st, ok := e.steps[e.current]; !ok || !st.Reachable {
		e.current = e.def.Steps[0].ID
	}
}

// RuntimeView is the serialized simulation state returned to the UI.
type RuntimeView struct {
	FormID         string            `json:"formId"`
	CurrentStepID  string            `json:"currentStepId"`
	FocusFieldID   string            `json:"focusFieldId"`
	Fields         []*FieldRuntime   `json:"fields"`
	Steps          []*StepRuntime    `json:"steps"`
	History        []HistoryEntry    `json:"history"`
	UnreachableNow []UnreachableItem `json:"unreachableNow"`
	Recomputed     []string          `json:"recomputed"`
}

// View renders the current state, including the field ids recomputed by the
// most recent edit (empty for a full recomputation).
func (e *Engine) View() *RuntimeView {
	fields := make([]*FieldRuntime, 0, len(e.def.Fields))
	for _, f := range e.def.Fields {
		fields = append(fields, e.fields[f.ID])
	}
	steps := make([]*StepRuntime, 0, len(e.def.Steps))
	for _, s := range e.def.Steps {
		steps = append(steps, e.steps[s.ID])
	}
	v := &RuntimeView{
		FormID:        e.def.ID,
		CurrentStepID: e.current,
		FocusFieldID:  e.focus,
		Fields:        fields,
		Steps:         steps,
		History:       append([]HistoryEntry{}, e.history...),
		Recomputed:    append([]string{}, e.lastRecomputed...),
	}
	v.UnreachableNow = e.runtimeManifest()
	return v
}

func (e *Engine) runtimeManifest() []UnreachableItem {
	var items []UnreachableItem
	for _, s := range e.def.Steps {
		if !e.steps[s.ID].Reachable {
			items = append(items, UnreachableItem{
				Kind: "step", ID: s.ID, StepID: s.ID,
				Reason: "not reachable under current values",
			})
		}
	}
	for _, f := range e.def.Fields {
		rt := e.fields[f.ID]
		if !rt.Visible {
			reason := "hidden by current values"
			if st, ok := e.steps[f.StepID]; ok && !st.Reachable {
				reason = "its step is not reachable under current values"
			}
			items = append(items, UnreachableItem{
				Kind: "field", ID: f.ID, StepID: f.StepID, Reason: reason,
			})
		}
	}
	return items
}

func sortedFieldIDs(m map[string]*FieldRuntime) []string {
	out := make([]string, 0, len(m))
	for id := range m {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func copyBoolMap(in map[string]bool) map[string]bool {
	out := make(map[string]bool, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func equalValues(a, b any) bool {
	return reflect.DeepEqual(a, b)
}
