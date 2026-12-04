package engine

import (
	"testing"

	"shortcut-hinter/internal/model"
)

func TestThreeLevelConflicts(t *testing.T) {
	e := testEngine(t)

	// 页面作用域：全局 g.find 与页面 p.find 跨级覆盖；p.dup1/p.dup2 同级冲突。
	active := e.CollectScopes(model.ScopePage, "")
	conflicts := e.DetectConflicts(active, model.ScopePage, "")

	pageFind := conflicts["p.find"]
	if len(pageFind) != 1 || pageFind[0].Level != model.LevelPage {
		t.Fatalf("page override conflict wrong: %+v", pageFind)
	}
	if pageFind[0].BindingA != "g.find" || pageFind[0].BindingB != "p.find" {
		t.Fatalf("override pair wrong: %+v", pageFind[0])
	}
	dup := conflicts["p.dup1"]
	if len(dup) != 1 || dup[0].Level != model.LevelPage || dup[0].BindingB != "p.dup2" {
		t.Fatalf("same-scope conflict wrong: %+v", dup)
	}

	// 弹窗作用域：d.save 遮蔽 g.save，级别为 dialog。
	dlg := e.CollectScopes(model.ScopeDialog, "settings")
	dlgConflicts := e.DetectConflicts(dlg, model.ScopeDialog, "settings")
	save := dlgConflicts["d.save"]
	if len(save) != 1 || save[0].Level != model.LevelDialog || save[0].BindingB != "g.save" {
		t.Fatalf("dialog shadowing wrong: %+v", save)
	}
}

func TestScopeSwitchRecomputes(t *testing.T) {
	e := testEngine(t)

	pageHints, err := e.Resolve(model.ResolveRequest{LayoutID: "us", Language: "zh-CN", Scope: model.ScopePage})
	if err != nil {
		t.Fatal(err)
	}
	dialogHints, err := e.Resolve(model.ResolveRequest{
		LayoutID: "us", Language: "zh-CN", Scope: model.ScopeDialog, DialogID: "settings",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(dialogHints) <= len(pageHints) {
		t.Fatalf("dialog scope should add dialog bindings: page=%d dialog=%d", len(pageHints), len(dialogHints))
	}
	foundDialogSave := false
	for _, h := range dialogHints {
		if h.BindingID == "d.save" {
			foundDialogSave = true
			if len(h.Conflicts) == 0 {
				t.Fatal("d.save should conflict with g.save after scope switch")
			}
		}
	}
	if !foundDialogSave {
		t.Fatal("dialog binding missing after scope switch")
	}
}

func TestReservedComboSuggestions(t *testing.T) {
	e := testEngine(t)
	us, _ := e.Layout("us")
	active := e.CollectScopes(model.ScopeGlobal, "")

	hints, err := e.Resolve(model.ResolveRequest{LayoutID: "us", Language: "zh-CN", Scope: model.ScopeGlobal})
	if err != nil {
		t.Fatal(err)
	}
	var reload *model.Hint
	for i := range hints {
		if hints[i].BindingID == "g.reload" {
			reload = &hints[i]
		}
	}
	if reload == nil {
		t.Fatal("reload binding missing")
	}
	if len(reload.Conflicts) == 0 || reload.Conflicts[0].Level != model.LevelReserved {
		t.Fatalf("reserved conflict missing: %+v", reload.Conflicts)
	}

	alts := e.SuggestAlternatives(us, "zh-CN", []string{"Ctrl"}, "KeyR", active)
	if len(alts) == 0 {
		t.Fatal("expected safe alternatives")
	}
	for _, a := range alts {
		if ComboID(a.Modifiers, a.Key) == "Ctrl+KeyR" {
			t.Fatal("alternative must not reuse reserved combo")
		}
		if a.Display == "" {
			t.Fatal("alternative display must be localized")
		}
	}
}

func TestHintOverrideDoesNotChangeBinding(t *testing.T) {
	e := testEngine(t)
	before, err := e.Resolve(model.ResolveRequest{LayoutID: "us", Language: "zh-CN", Scope: model.ScopeGlobal})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.OverrideHintText("g.save", "zh-CN", "自定义保存文案"); err != nil {
		t.Fatal(err)
	}
	after, err := e.Resolve(model.ResolveRequest{LayoutID: "us", Language: "zh-CN", Scope: model.ScopeGlobal})
	if err != nil {
		t.Fatal(err)
	}
	var b, a *model.Hint
	for i := range before {
		if before[i].BindingID == "g.save" {
			b = &before[i]
		}
	}
	for i := range after {
		if after[i].BindingID == "g.save" {
			a = &after[i]
		}
	}
	if a.HintText != "自定义保存文案" {
		t.Fatalf("override text = %q", a.HintText)
	}
	if a.Combo.Display != b.Combo.Display || a.Combo.PhysicalCode != b.Combo.PhysicalCode {
		t.Fatal("changing hint text must not change the actual shortcut")
	}
}
