package langpack

import (
	"context"
	"testing"
)

func TestLoadModules_OnDemandUnionAndCache(t *testing.T) {
	packs := happyPacks(t, "v1", "zh-CN")
	h := newTestHarness(t, okModuleFn(packs))
	ctx := context.Background()

	first, err := h.loader.SwitchLanguage(ctx, "zh-CN", []string{"common"})
	if err != nil {
		t.Fatal(err)
	}
	if first.Report.Ready != 1 || h.fetch.CallCount() != 1 {
		t.Fatalf("initial common load report=%+v calls=%d", first.Report, h.fetch.CallCount())
	}

	second, err := h.loader.LoadModules(ctx, "zh-CN", []string{"editor"})
	if err != nil {
		t.Fatal(err)
	}
	if second.Report.Cached != 1 || second.Report.Ready != 1 {
		t.Fatalf("on-demand run report=%+v want cached=1 ready=1", second.Report)
	}
	if got := h.fetch.CallCount(); got != 2 {
		t.Fatalf("only editor should be fetched on demand; calls=%d want 2", got)
	}
	if second.Dict["editor.save"] != "保存-zh-CN" {
		t.Fatalf("on-demand editor content missing: %q", second.Dict["editor.save"])
	}

	third, err := h.loader.LoadModules(ctx, "zh-CN", []string{"panel"})
	if err != nil {
		t.Fatal(err)
	}
	if third.Report.Cached != 2 || third.Report.Ready != 1 {
		t.Fatalf("third run report=%+v want cached=2 ready=1", third.Report)
	}
	if got := h.fetch.CallCount(); got != 3 {
		t.Fatalf("panel should be the only new fetch; calls=%d want 3", got)
	}
}
