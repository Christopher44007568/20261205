// Package form implements a local rule-driven form simulator: a single field
// dependency graph powers visibility, required state, validation and step
// jumps, with static detection of cycles, contradictory rules and
// permanently unreachable fields.
package form

// FieldType enumerates the supported primitive field value kinds.
type FieldType string

const (
	FieldText   FieldType = "text"
	FieldNumber FieldType = "number"
	FieldBool   FieldType = "bool"
	FieldSelect FieldType = "select"
)

// Field is a single input slot inside a step.
type Field struct {
	ID      string    `json:"id"`
	StepID  string    `json:"stepId"`
	Label   string    `json:"label"`
	Type    FieldType `json:"type"`
	Options []string  `json:"options,omitempty"`
	Initial any       `json:"initial,omitempty"`
	Min     *float64  `json:"min,omitempty"`
	Max     *float64  `json:"max,omitempty"`
}

// RuleKind identifies which aspect of the form a rule drives. All kinds are
// registered in the same dependency graph.
type RuleKind string

const (
	RuleVisible  RuleKind = "visible"
	RuleRequired RuleKind = "required"
	RuleJump     RuleKind = "jump"
	RuleValidate RuleKind = "validate"
)

// Rule is one local rule. When nil the rule is unconditional.
type Rule struct {
	ID      string   `json:"id"`
	Kind    RuleKind `json:"kind"`
	FieldID string   `json:"fieldId,omitempty"`
	StepID  string   `json:"stepId,omitempty"`
	When    *Expr    `json:"when,omitempty"`
	// Visible/required: target visibility/required outcome when When holds.
	Value bool `json:"value,omitempty"`
	// Jump: destination step id.
	ToStepID string `json:"toStepId,omitempty"`
	// Validate: error message when When holds.
	Message string `json:"message,omitempty"`
}

// Step is one form screen. NextStepID is the default linear successor.
type Step struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	NextStepID string `json:"nextStepId,omitempty"`
}

// FormDef is the complete, source-of-truth definition of a conditional form.
type FormDef struct {
	ID     string  `json:"id"`
	Title  string  `json:"title"`
	Steps  []Step  `json:"steps"`
	Fields []Field `json:"fields"`
	Rules  []Rule  `json:"rules"`
}

// ExprKind enumerates expression AST node types.
type ExprKind string

const (
	ExprLit ExprKind = "lit"
	ExprRef ExprKind = "ref"
	ExprNot ExprKind = "not"
	ExprAnd ExprKind = "and"
	ExprOr  ExprKind = "or"
	ExprCmp ExprKind = "cmp"
)

// Expr is a small boolean/arithmetic comparison expression. JSON uses a tagged
// map shape so the AST round-trips cleanly.
//
//	lit:  {"kind":"lit","value": <bool|number|string>}
//	ref:  {"kind":"ref","field":"a"}
//	not:  {"kind":"not","operand": <expr>}
//	and/or: {"kind":"and","operands":[<expr>, ...]}
//	cmp:  {"kind":"cmp","op":"eq|ne|gt|ge|lt|le","left":<expr>,"right":<expr>}
type Expr struct {
	Kind     ExprKind `json:"kind"`
	Value    any      `json:"value,omitempty"`
	Field    string   `json:"field,omitempty"`
	Op       string   `json:"op,omitempty"`
	Operand  *Expr    `json:"operand,omitempty"`
	Operands []*Expr  `json:"operands,omitempty"`
	Left     *Expr    `json:"left,omitempty"`
	Right    *Expr    `json:"right,omitempty"`
}

// Lit builds a literal expression node.
func Lit(v any) *Expr { return &Expr{Kind: ExprLit, Value: v} }

// Ref builds a field-reference expression node.
func Ref(field string) *Expr { return &Expr{Kind: ExprRef, Field: field} }

// Not builds a negation node.
func Not(e *Expr) *Expr { return &Expr{Kind: ExprNot, Operand: e} }

// And builds a conjunction node.
func And(es ...*Expr) *Expr { return &Expr{Kind: ExprAnd, Operands: es} }

// Or builds a disjunction node.
func Or(es ...*Expr) *Expr { return &Expr{Kind: ExprOr, Operands: es} }

// Cmp builds a comparison node.
func Cmp(op string, left, right *Expr) *Expr {
	return &Expr{Kind: ExprCmp, Op: op, Left: left, Right: right}
}

// Eq is the equality comparison helper.
func Eq(left, right *Expr) *Expr { return Cmp("eq", left, right) }

// Gt is the greater-than comparison helper.
func Gt(left, right *Expr) *Expr { return Cmp("gt", left, right) }

// FieldIDs returns the ordered ids of the fields owned by a step.
func (d *FormDef) FieldIDs(stepID string) []string {
	var ids []string
	for _, f := range d.Fields {
		if f.StepID == stepID {
			ids = append(ids, f.ID)
		}
	}
	return ids
}

// Field looks a field up by id.
func (d *FormDef) Field(id string) *Field {
	for i := range d.Fields {
		if d.Fields[i].ID == id {
			return &d.Fields[i]
		}
	}
	return nil
}

// Step looks a step up by id.
func (d *FormDef) Step(id string) *Step {
	for i := range d.Steps {
		if d.Steps[i].ID == id {
			return &d.Steps[i]
		}
	}
	return nil
}
