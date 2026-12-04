package form

import (
	"testing"
)

func TestCycleAndContradictionBlockSimulation(t *testing.T) {
	cycle := demoCycle()
	report := Analyze(cycle)
	if !report.Blocking {
		t.Fatal("expected cycle form to block simulation")
	}
	foundCycle := false
	for _, d := range report.Diagnostics {
		if d.Code == "rule_cycle" {
			foundCycle = true
		}
	}
	if !foundCycle {
		t.Fatal("expected rule_cycle diagnostic")
	}
	if _, err := NewEngine(cycle, report); err == nil {
		t.Fatal("engine must refuse to start on cyclic rules")
	}

	contra := demoContradiction()
	report2 := Analyze(contra)
	if !report2.Blocking {
		t.Fatal("expected contradictory required rules to block simulation")
	}
	foundContra := false
	for _, d := range report2.Diagnostics {
		if d.Code == "contradictory_rules" {
			foundContra = true
		}
	}
	if !foundContra {
		t.Fatal("expected contradictory_rules diagnostic")
	}
}

func TestUnreachableDetection(t *testing.T) {
	report := Analyze(demoUnreachable())
	if report.Blocking {
		t.Fatal("unreachable fields are warnings, not blocking")
	}
	var kinds []string
	for _, u := range report.Unreachable {
		kinds = append(kinds, u.Kind+":"+u.ID)
	}
	assertContains(t, kinds, "step:s3")
	assertContains(t, kinds, "field:q2")
	assertContains(t, kinds, "field:q3")
}

func TestVisibilityRequiredAndJump(t *testing.T) {
	d := demoHealthy()
	eng, err := NewEngine(d, Analyze(d))
	if err != nil {
		t.Fatal(err)
	}
	// transport starts hidden because attend=false.
	if eng.fields["transport"].Visible {
		t.Fatal("transport should be hidden initially")
	}
	// taxNo is not required while invoice=false.
	if eng.fields["taxNo"].Required {
		t.Fatal("taxNo should not be required initially")
	}
	if err := eng.SetValue("attend", true); err != nil {
		t.Fatal(err)
	}
	if !eng.fields["transport"].Visible {
		t.Fatal("transport should show when attending offline")
	}
	if err := eng.SetValue("invoice", true); err != nil {
		t.Fatal(err)
	}
	if !eng.fields["taxNo"].Required {
		t.Fatal("taxNo becomes required when invoice is requested")
	}
	// With invoice=false the s2 -> s4 jump fires and s3 stays reachable via
	// the default edge anyway; verify jump resolution directly.
	if err := eng.SetValue("invoice", false); err != nil {
		t.Fatal(err)
	}
	next := eng.stepSuccessors("s2")
	assertContains(t, next, "s3")
	assertContains(t, next, "s4")
	if eng.steps["s2"].JumpTo != "s4" {
		t.Fatalf("expected active jump s2->s4, got %q", eng.steps["s2"].JumpTo)
	}
}

func TestIncrementalRecomputeOnlyAffected(t *testing.T) {
	d := demoHealthy()
	eng, err := NewEngine(d, Analyze(d))
	if err != nil {
		t.Fatal(err)
	}
	if err := eng.SetValue("name", "Alice"); err != nil {
		t.Fatal(err)
	}
	// name feeds no rule, so only the edited field is in the closure.
	if len(eng.lastRecomputed) != 1 || eng.lastRecomputed[0] != "name" {
		t.Fatalf("unexpected recomputed set %v", eng.lastRecomputed)
	}
	if err := eng.SetValue("attend", true); err != nil {
		t.Fatal(err)
	}
	// attend drives transport visibility, so both fields must be recomputed.
	assertContains(t, eng.lastRecomputed, "attend")
	assertContains(t, eng.lastRecomputed, "transport")
}

func TestRestoreKeepsHistoryAndFocus(t *testing.T) {
	d := demoHealthy()
	eng, err := NewEngine(d, Analyze(d))
	if err != nil {
		t.Fatal(err)
	}
	_ = eng.SetValue("name", "Alice")
	_ = eng.SetValue("name", "Bob")
	before := len(eng.history)
	if err := eng.RestoreField("name"); err != nil {
		t.Fatal(err)
	}
	if len(eng.history) != before+1 {
		t.Fatal("restore must append, not truncate the change path")
	}
	last := eng.history[len(eng.history)-1]
	if !last.Restore || last.To != "" {
		t.Fatalf("restore entry mismatch: %+v", last)
	}
	if eng.focus != "name" {
		t.Fatalf("focus must stay on restored field, got %q", eng.focus)
	}
}

func TestSnapshotRoundTrip(t *testing.T) {
	d := demoHealthy()
	eng, err := NewEngine(d, Analyze(d))
	if err != nil {
		t.Fatal(err)
	}
	_ = eng.SetValue("attend", true)
	_ = eng.SetValue("name", "Carol")
	snap := eng.Snapshot(1)
	restored, err := RestoreEngine(d, Analyze(d), snap)
	if err != nil {
		t.Fatal(err)
	}
	if restored.values["name"] != "Carol" || restored.values["attend"] != true {
		t.Fatal("restored values mismatch")
	}
	if len(restored.history) != 2 || restored.focus != "name" {
		t.Fatal("restored history/focus mismatch")
	}
	if !restored.fields["transport"].Visible {
		t.Fatal("restored engine must recompute derived visibility")
	}
}

func TestRuntimeUnreachableManifest(t *testing.T) {
	d := demoHealthy()
	eng, err := NewEngine(d, Analyze(d))
	if err != nil {
		t.Fatal(err)
	}
	// confirm=false means s4 jumps back; s3 is reachable by default edges.
	manifest := eng.View().UnreachableNow
	hidden := map[string]bool{}
	for _, item := range manifest {
		hidden[item.Kind+":"+item.ID] = true
	}
	if hidden["field:transport"] == false {
		t.Fatal("hidden transport must appear in runtime manifest")
	}
}

func TestExprEvalAndRefs(t *testing.T) {
	e := And(Ref("a"), Gt(Ref("b"), Lit(float64(3))))
	refs := Refs(e)
	assertContains(t, refs, "a")
	assertContains(t, refs, "b")
	ok, err := Eval(e, map[string]any{"a": true, "b": float64(4)})
	if err != nil || !ok {
		t.Fatalf("expected true, got %v err=%v", ok, err)
	}
	ok, _ = Eval(e, map[string]any{"a": true, "b": float64(1)})
	if ok {
		t.Fatal("expected comparison false")
	}
}

func assertContains(t *testing.T, got []string, want string) {
	t.Helper()
	for _, g := range got {
		if g == want {
			return
		}
	}
	t.Fatalf("expected %q in %v", want, got)
}
