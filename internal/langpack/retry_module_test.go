package langpack

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
)

func TestRetryModule_OnlyRetriesTheNamedModule(t *testing.T) {
	var editorCalls, panelCalls int32
	fn := func(ctx context.Context, req Request) (*Response, error) {
		switch req.Module {
		case "editor":
			n := atomic.AddInt32(&editorCalls, 1)
			if n == 1 {
				return nil, &FetchError{Code: CodeFetchFailed, Resource: req.Resource, Status: 500, Message: "editor boom"}
			}
			return packResponse(mustPack(t, "v1", "zh-CN", "editor", 2, map[string]string{"editor.save": "编辑器恢复"}))
		case "panel":
			atomic.AddInt32(&panelCalls, 1)
			return packResponse(mustPack(t, "v1", "zh-CN", "panel", 1, map[string]string{"panel.title": "面板正常"}))
		default:
			return packResponse(mustPack(t, "v1", req.Lang, req.Module, 1, map[string]string{req.Module + ".k": "ok"}))
		}
	}
	h := newTestHarness(t, fn)

	snap1, err := h.loader.SwitchLanguage(context.Background(), "zh-CN", []string{"common", "editor", "panel"})
	if err != nil {
		t.Fatal(err)
	}
	if snap1.Modules["editor"].Status != StatusDegraded {
		t.Fatalf("editor should be degraded: %s", snap1.Modules["editor"].Status)
	}
	before := h.fetch.CallCount()

	snap2, err := h.loader.RetryModule(context.Background(), "editor")
	if err != nil {
		t.Fatal(err)
	}
	newCalls := h.fetch.CallResources()[before:]
	if len(newCalls) != 1 || !strings.Contains(newCalls[0], "/editor.json") {
		t.Fatalf("RetryModule must fetch only editor, got %v", newCalls)
	}
	if snap2.Modules["editor"].Status != StatusReady || snap2.Dict["editor.save"] != "编辑器恢复" {
		t.Fatalf("editor not recovered: %+v", snap2.Modules["editor"])
	}
	if got := atomic.LoadInt32(&panelCalls); got != 1 {
		t.Fatalf("panel must not be re-requested by a single-module retry, calls=%d", got)
	}

	// Retrying a healthy module is a no-op that returns the active snapshot.
	before2 := h.fetch.CallCount()
	snap3, err := h.loader.RetryModule(context.Background(), "common")
	if err != nil {
		t.Fatal(err)
	}
	if snap3 != h.loader.Active() {
		t.Fatal("retry of a healthy module must return active snapshot without a new commit")
	}
	if h.fetch.CallCount() != before2 {
		t.Fatal("healthy module retry must not issue requests")
	}
}
