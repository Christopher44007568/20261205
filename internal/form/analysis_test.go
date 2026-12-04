package form

import "testing"

func TestOppositeValueContradictionBlocks(t *testing.T) {
	d := &FormDef{
		ID:    "t-opposite",
		Steps: []Step{{ID: "s1"}},
		Fields: []Field{
			{ID: "flag", StepID: "s1", Type: FieldBool},
			{ID: "note", StepID: "s1", Type: FieldText},
		},
		Rules: []Rule{
			{ID: "show", Kind: RuleVisible, FieldID: "note", When: Ref("flag"), Value: true},
			{ID: "hide", Kind: RuleVisible, FieldID: "note", When: Lit(true), Value: false},
		},
	}
	report := Analyze(d)
	if !report.Blocking {
		t.Fatal("overlapping opposite visibility rules must block")
	}
}

func TestSameValueMutuallyExclusiveConditionsBlock(t *testing.T) {
	d := &FormDef{
		ID:    "t-exclusive",
		Steps: []Step{{ID: "s1"}},
		Fields: []Field{
			{ID: "flag", StepID: "s1", Type: FieldBool},
			{ID: "note", StepID: "s1", Type: FieldText},
		},
		Rules: []Rule{
			{ID: "req-a", Kind: RuleRequired, FieldID: "note", When: Ref("flag"), Value: true},
			{ID: "req-b", Kind: RuleRequired, FieldID: "note", When: Not(Ref("flag")), Value: true},
		},
	}
	report := Analyze(d)
	if !report.Blocking {
		t.Fatal("same outcome under mutually exclusive conditions must block")
	}
}

func TestDeadRuleWarnsButDoesNotBlock(t *testing.T) {
	d := &FormDef{
		ID:     "t-dead",
		Steps:  []Step{{ID: "s1"}},
		Fields: []Field{{ID: "note", StepID: "s1", Type: FieldText}},
		Rules: []Rule{
			{ID: "impossible", Kind: RuleRequired, FieldID: "note",
				When: And(Lit(true), Not(Lit(true))), Value: true},
		},
	}
	report := Analyze(d)
	if report.Blocking {
		t.Fatal("dead rules are warnings, not blocking")
	}
	found := false
	for _, dg := range report.Diagnostics {
		if dg.Code == "dead_rule" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected dead_rule warning")
	}
}

func TestSharedGraphCarriesAllRuleKinds(t *testing.T) {
	g, _ := BuildGraph(demoHealthy())
	kinds := map[RuleKind]bool{}
	for _, e := range g.edges {
		kinds[e.kind] = true
	}
	for _, want := range []RuleKind{RuleVisible, RuleRequired, RuleValidate, RuleJump} {
		if !kinds[want] {
			t.Fatalf("shared graph missing edge kind %s", want)
		}
	}
	if len(g.AffectedRules("attend")) == 0 {
		t.Fatal("attend must drive at least one rule in the shared graph")
	}
}
