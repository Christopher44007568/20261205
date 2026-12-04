package engine

import (
	"testing"

	"shortcut-hinter/internal/model"
)

func testEngine(t *testing.T) *Engine {
	t.Helper()
	us := model.Layout{
		ID: "us", Keys: []model.PhysicalKey{
			{Code: "KeyS", Row: 2, Col: 4},
			{Code: "KeyD", Row: 2, Col: 5},
			{Code: "KeyF", Row: 2, Col: 6},
			{Code: "KeyQ", Row: 2, Col: 0},
			{Code: "KeyW", Row: 2, Col: 1},
		},
		Labels:      map[string]string{"KeyS": "s", "KeyD": "d", "KeyF": "f", "KeyQ": "q", "KeyW": "w"},
		ShiftLabels: map[string]string{"KeyS": "S", "KeyD": "D", "KeyF": "F"},
	}
	de := model.Layout{
		ID: "de", Keys: us.Keys,
		Labels:            map[string]string{"KeyS": "s", "KeyD": "d", "KeyF": "f", "KeyQ": "q", "KeyW": "w"},
		LogicalToPhysical: map[string]string{"KeyY": "KeyZ", "KeyZ": "KeyY"},
	}
	km := &model.Keymap{
		Bindings: map[string]model.BindingList{
			"global": {
				{ID: "g.save", Action: "save", Modifiers: []string{"ctrl"}, Key: "KeyS"},
				{ID: "g.find", Action: "find", Modifiers: []string{"ctrl"}, Key: "KeyF"},
				{ID: "g.reload", Action: "reload", Modifiers: []string{"ctrl"}, Key: "KeyR"},
			},
			"page": {
				{ID: "p.find", Action: "findInPage", Modifiers: []string{"ctrl"}, Key: "KeyF"},
				{ID: "p.dup1", Action: "dup", Modifiers: []string{"ctrl", "shift"}, Key: "KeyD"},
				{ID: "p.dup2", Action: "copy", Modifiers: []string{"ctrl", "shift"}, Key: "KeyD"},
				{ID: "p.accent", Action: "accent", Modifiers: []string{"shift"}, Key: "KeyE"},
			},
			"dialog:settings": {
				{ID: "d.save", Action: "saveSettings", Modifiers: []string{"ctrl"}, Key: "KeyS"},
			},
		},
	}
	reserved := []model.ReservedCombo{
		{Modifiers: []string{"Ctrl"}, Key: "KeyR", Owner: "browser", ReasonKey: "reason.browser.reload"},
	}
	messages := map[string]map[string]string{
		"zh-CN": {"mod.ctrl": "Ctrl", "mod.shift": "Shift", "reason.browser.reload": "浏览器保留：刷新"},
		"de-DE": {"mod.ctrl": "Strg", "mod.shift": "Umschalt"},
	}
	return New([]model.Layout{us, de}, km, reserved, messages, map[string]map[string]string{})
}

func TestNormalizeModifiers(t *testing.T) {
	got := NormalizeModifiers([]string{"shift", "cmd", "ctrl", "ctrl"})
	want := []string{"Ctrl", "Shift", "Meta"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}

func TestDisplayComboLocalization(t *testing.T) {
	e := testEngine(t)
	us, _ := e.Layout("us")
	if got := e.DisplayCombo(us, "zh-CN", []string{"Ctrl", "Shift"}, "KeyS"); got != "Ctrl+Shift+S" {
		t.Fatalf("zh display = %q", got)
	}
	de, _ := e.Layout("de")
	if got := e.DisplayCombo(de, "de-DE", []string{"Ctrl"}, "KeyS"); got != "Strg+s" {
		t.Fatalf("de display = %q", got)
	}
}

func TestPhysicalPositionStableAcrossLayout(t *testing.T) {
	e := testEngine(t)
	us, _ := e.Layout("us")
	de, _ := e.Layout("de")
	// 逻辑 KeyS 在两套布局里都解析到同一物理位置。
	if physicalCode(us, "KeyS") != "KeyS" || physicalCode(de, "KeyS") != "KeyS" {
		t.Fatal("unexpected physical code")
	}
	if pos := physicalPos(de, "KeyS"); pos != [2]int{2, 4} {
		t.Fatalf("physical pos = %v", pos)
	}
}

func TestIMEEffect(t *testing.T) {
	cmd := model.Binding{Modifiers: []string{"Ctrl"}, Key: "KeyS"}
	bare := model.Binding{Modifiers: []string{"Shift"}, Key: "KeyE"}
	if imeEffect(cmd, true) != "passthrough" {
		t.Fatal("ctrl combo should pass through")
	}
	if imeEffect(bare, true) != "swallowed" {
		t.Fatal("bare shifted key should be swallowed")
	}
	if imeEffect(bare, false) != "none" {
		t.Fatal("ime inactive should be none")
	}
}
