package form

import (
	"fmt"
	"sort"
)

// FieldRuntime is the live computed state of one field.
type FieldRuntime struct {
	ID       string   `json:"id"`
	StepID   string   `json:"stepId"`
	Value    any      `json:"value"`
	Visible  bool     `json:"visible"`
	Required bool     `json:"required"`
	Errors   []string `json:"errors"`
	Touched  bool     `json:"touched"`
}

// StepRuntime is the live computed state of one step.
type StepRuntime struct {
	ID            string   `json:"id"`
	Reachable     bool     `json:"reachable"`
	JumpTo        string   `json:"jumpTo,omitempty"`
	FiredJumpRule string   `json:"firedJumpRule,omitempty"`
	FieldIDs      []string `json:"fieldIds"`
}

// HistoryEntry records one value change. Restores are recorded too, so the
// full change path survives round trips back to original values.
type HistoryEntry struct {
	Seq     int    `json:"seq"`
	FieldID string `json:"fieldId"`
	From    any    `json:"from"`
	To      any    `json:"to"`
	Restore bool   `json:"restore"`
}

// Snapshot is the serializable state of a running simulation, persisted on
// close and reloaded on re-entry.
type Snapshot struct {
	FormID        string          `json:"formId"`
	Values        map[string]any  `json:"values"`
	InitialValues map[string]any  `json:"initialValues"`
	History       []HistoryEntry  `json:"history"`
	FocusFieldID  string          `json:"focusFieldId"`
	CurrentStepID string          `json:"currentStepId"`
	Touched       map[string]bool `json:"touched"`
	Epoch         int             `json:"epoch"`
}

// Engine runs one simulation against an analyzed, non-blocking form.
type Engine struct {
	def            *FormDef
	graph          *Graph
	solver         *Solver
	values         map[string]any
	initial        map[string]any
	touched        map[string]bool
	fields         map[string]*FieldRuntime
	steps          map[string]*StepRuntime
	history        []HistoryEntry
	focus          string
	current        string
	seq            int
	lastRecomputed []string
}

// NewEngine refuses to construct when analysis blocks simulation.
func NewEngine(d *FormDef, analysis *Analysis) (*Engine, error) {
	if analysis == nil {
		analysis = Analyze(d)
	}
	if analysis.Blocking {
		return nil, fmt.Errorf("form %q fails static analysis; simulation blocked", d.ID)
	}
	g, _ := BuildGraph(d)
	e := &Engine{
		def:     d,
		graph:   g,
		solver:  NewSolver(d),
		values:  map[string]any{},
		initial: map[string]any{},
		touched: map[string]bool{},
		fields:  map[string]*FieldRuntime{},
		steps:   map[string]*StepRuntime{},
		current: d.Steps[0].ID,
	}
	for _, f := range d.Fields {
		v := f.Initial
		e.values[f.ID] = v
		e.initial[f.ID] = v
	}
	e.recomputeAll()
	return e, nil
}

// RestoreEngine rebuilds an engine from a persisted snapshot.
func RestoreEngine(d *FormDef, analysis *Analysis, snap *Snapshot) (*Engine, error) {
	e, err := NewEngine(d, analysis)
	if err != nil {
		return nil, err
	}
	for id, v := range snap.Values {
		if e.def.Field(id) != nil {
			e.values[id] = v
		}
	}
	e.history = append([]HistoryEntry{}, snap.History...)
	e.focus = snap.FocusFieldID
	e.current = snap.CurrentStepID
	if e.current == "" {
		e.current = d.Steps[0].ID
	}
	for id, t := range snap.Touched {
		e.touched[id] = t
	}
	if len(e.history) > 0 {
		e.seq = e.history[len(e.history)-1].Seq
	}
	e.recomputeAll()
	return e, nil
}

// Snapshot captures the full state for persistence.
func (e *Engine) Snapshot(epoch int) *Snapshot {
	values := make(map[string]any, len(e.values))
	for k, v := range e.values {
		values[k] = v
	}
	return &Snapshot{
		FormID:        e.def.ID,
		Values:        values,
		InitialValues: e.initial,
		History:       append([]HistoryEntry{}, e.history...),
		FocusFieldID:  e.focus,
		CurrentStepID: e.current,
		Touched:       copyBoolMap(e.touched),
		Epoch:         epoch,
	}
}

// SetValue applies one user edit and recomputes only affected rules. Focus
// follows the edited field and is preserved across restores.
func (e *Engine) SetValue(fieldID string, value any) error {
	if e.def.Field(fieldID) == nil {
		return fmt.Errorf("unknown field %q", fieldID)
	}
	from := e.values[fieldID]
	if equalValues(from, value) {
		e.focus = fieldID
		e.lastRecomputed = nil
		return nil
	}
	e.seq++
	e.values[fieldID] = value
	e.touched[fieldID] = true
	e.focus = fieldID
	e.lastRecomputed = nil
	e.history = append(e.history, HistoryEntry{
		Seq: e.seq, FieldID: fieldID, From: from, To: value,
		Restore: equalValues(e.initial[fieldID], value),
	})
	e.recomputeAffected(fieldID)
	return nil
}

// RestoreField returns one field to its initial value. The change path is kept
// and extended rather than truncated, and focus stays on the field.
func (e *Engine) RestoreField(fieldID string) error {
	f := e.def.Field(fieldID)
	if f == nil {
		return fmt.Errorf("unknown field %q", fieldID)
	}
	return e.SetValue(fieldID, e.initial[fieldID])
}

// SetFocus updates the focus position without changing any value.
func (e *Engine) SetFocus(fieldID string) { e.focus = fieldID }

// GoToStep moves the current position to a reachable step.
func (e *Engine) GoToStep(stepID string) error {
	st, ok := e.steps[stepID]
	if !ok || !st.Reachable {
		return fmt.Errorf("step %q is not reachable", stepID)
	}
	e.current = stepID
	return nil
}

// recomputeAll evaluates every rule; used at construction and restore.
func (e *Engine) recomputeAll() {
	e.lastRecomputed = nil
	for _, f := range e.def.Fields {
		e.fields[f.ID] = &FieldRuntime{ID: f.ID, StepID: f.StepID, Value: e.values[f.ID]}
	}
	for _, s := range e.def.Steps {
		e.steps[s.ID] = &StepRuntime{ID: s.ID, FieldIDs: e.def.FieldIDs(s.ID)}
	}
	e.evalFieldRules(sortedFieldIDs(e.fields))
	e.evalSteps()
	e.reconcileHidden()
}

// recomputeAffected re-evaluates only rules downstream of one changed field,
// then propagates transitively through the shared graph. Steps and fields
// outside the affected set keep their previously computed state untouched.
func (e *Engine) recomputeAffected(changed string) {
	affectedFields, affectedSteps := e.closure(changed)
	ids := make([]string, 0, len(affectedFields))
	for id := range affectedFields {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if rt, ok := e.fields[id]; ok {
			rt.Value = e.values[id]
		}
	}
	e.evalFieldRules(ids)
	e.evalStepsAffected(affectedSteps)
	e.reconcileHidden()
	e.lastRecomputed = ids
}

// closure walks the shared graph from the changed field to collect every
// affected field node and step node.
func (e *Engine) closure(changed string) (map[string]bool, map[string]bool) {
	fields := map[string]bool{changed: true}
	steps := map[string]bool{}
	queue := []string{fieldNode(changed)}
	seen := map[string]bool{fieldNode(changed): true}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		for _, ed := range e.graph.out[n] {
			if seen[ed.to] {
				continue
			}
			seen[ed.to] = true
			queue = append(queue, ed.to)
			switch {
			case len(ed.to) > 6 && ed.to[:6] == "field:":
				fields[ed.to[6:]] = true
			case len(ed.to) > 5 && ed.to[:5] == "step:":
				steps[ed.to[5:]] = true
			case len(ed.to) > 5 && ed.to[:5] == "jump:":
				// The jump node itself fans out to its target step.
				for _, sub := range e.graph.out[ed.to] {
					if len(sub.to) > 5 && sub.to[:5] == "step:" && !seen[sub.to] {
						seen[sub.to] = true
						queue = append(queue, sub.to)
						steps[sub.to[5:]] = true
					}
				}
			}
		}
	}
	return fields, steps
}
