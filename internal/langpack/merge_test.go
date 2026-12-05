package langpack

import (
	"context"
	"testing"
)

func TestMergeProtected_NewerUnmergedWinsOverFallback(t *testing.T) {
	base := map[string]string{
		"editor.save": "回退旧保存",
		"editor.old":  "旧回退独有",
	}
	edits := []LocalEdit{
		{Key: "editor.save", Value: "较新未合并：保存草稿", Revision: 102, Origin: "user"},
		{Key: "editor.draft", Value: "未合并新键", Revision: 101, Origin: "offline"},
	}
	got := MergeProtected(base, 1, nil, 0, edits)
	if got.Strings["editor.save"] != "较新未合并：保存草稿" {
		t.Fatalf("newer unmerged edit must beat fallback, got %q", got.Strings["editor.save"])
	}
	if got.Strings["editor.draft"] != "未合并新键" {
		t.Fatal("new unmerged key must be preserved")
	}
	if got.Strings["editor.old"] != "旧回退独有" {
		t.Fatal("fallback-only keys must remain")
	}
	if len(got.Protected) != 2 || got.Protected[0] != "editor.draft" || got.Protected[1] != "editor.save" {
		t.Fatalf("protected keys wrong: %v", got.Protected)
	}
}

func TestMergeProtected_OlderEditLosesToNewerServer(t *testing.T) {
	base := map[string]string{"editor.save": "回退"}
	incoming := map[string]string{"editor.save": "服务器最新"}
	edits := []LocalEdit{
		{Key: "editor.save", Value: "过期本地改法", Revision: 2},
		{Key: "editor.note", Value: "仍然较新的本地注记", Revision: 9},
	}
	got := MergeProtected(base, 1, incoming, 3, edits)
	if got.Strings["editor.save"] != "服务器最新" {
		t.Fatalf("older unmerged edit must not override newer server, got %q", got.Strings["editor.save"])
	}
	if got.Strings["editor.note"] != "仍然较新的本地注记" {
		t.Fatal("newer edit on another key must still be protected")
	}
	if len(got.Superseded) != 1 || got.Superseded[0] != "editor.save" {
		t.Fatalf("superseded list wrong: %v", got.Superseded)
	}
	if len(got.Protected) != 1 || got.Protected[0] != "editor.note" {
		t.Fatalf("protected list wrong: %v", got.Protected)
	}
}

func TestLoader_FallbackRecoveryProtectsUnmergedAcrossRetry(t *testing.T) {
	editorRes := ResolveResource("langpack/{version}/{lang}/{module}.json", "v1", "zh-CN", "editor")
	var editorCalls int
	fn := func(ctx context.Context, req Request) (*Response, error) {
		if req.Resource == editorRes {
			editorCalls++
			if editorCalls == 1 {
				return nil, &FetchError{Code: CodeNotFound, Resource: editorRes, Status: 404, Message: "editor missing"}
			}
			return packResponse(mustPack(t, "v1", "zh-CN", "editor", 2, map[string]string{
				"editor.save": "服务器保存",
			}))
		}
		return packResponse(mustPack(t, "v1", req.Lang, req.Module, 1, map[string]string{req.Module + ".k": "ok"}))
	}
	h := newTestHarness(t, fn)
	// Newer unmerged content exists before the failure/recovery.
	h.loader.Unmerged().AddEdit("zh-CN", "editor", LocalEdit{
		Key: "editor.save", Value: "较新未合并：我的措辞", Revision: 100, Origin: "user-draft",
	})

	snap1, err := h.loader.SwitchLanguage(context.Background(), "zh-CN", []string{"common", "editor"})
	if err != nil {
		t.Fatal(err)
	}
	if snap1.Modules["editor"].Status != StatusDegraded {
		t.Fatalf("want degraded, got %s", snap1.Modules["editor"].Status)
	}
	if snap1.Dict["editor.save"] != "较新未合并：我的措辞" {
		t.Fatalf("fallback merge must protect newer unmerged content, got %q", snap1.Dict["editor.save"])
	}
	if len(snap1.Modules["editor"].Protected) != 1 {
		t.Fatalf("protected keys expected 1, got %v", snap1.Modules["editor"].Protected)
	}

	snap2, err := h.loader.RetryFailed(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snap2.Modules["editor"].Status != StatusReady {
		t.Fatalf("retry should succeed, got %s", snap2.Modules["editor"].Status)
	}
	if snap2.Dict["editor.save"] != "较新未合并：我的措辞" {
		t.Fatalf("recovery merge must still protect newer unmerged content over server rev2, got %q", snap2.Dict["editor.save"])
	}
	// The store retains the unmerged edit; fallback/retry never clears it.
	if edits := h.loader.Unmerged().For("zh-CN", "editor"); len(edits) != 1 {
		t.Fatalf("unmerged store must retain content, got %d edits", len(edits))
	}
}

func TestUnmergedStore_AddMonotonicAndClear(t *testing.T) {
	s := NewUnmergedStore()
	e1 := s.Add("zh-CN", "editor", "k", "v1", "user")
	e2 := s.Add("zh-CN", "editor", "k", "v2", "user")
	if e2.Revision <= e1.Revision {
		t.Fatal("auto revisions must increase")
	}
	if got := s.For("zh-CN", "editor"); len(got) != 2 || got[0].Revision != e1.Revision {
		t.Fatal("For must return edits sorted by revision")
	}
	s.Clear()
	if len(s.For("zh-CN", "editor")) != 0 {
		t.Fatal("Clear must remove all edits")
	}
}
