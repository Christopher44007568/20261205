package langpack

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func happyPacks(t *testing.T, version, lang string) map[string]*ModulePack {
	t.Helper()
	res := func(id string) string {
		return ResolveResource("langpack/{version}/{lang}/{module}.json", version, lang, id)
	}
	return map[string]*ModulePack{
		res("common"): mustPack(t, version, lang, "common", 1, map[string]string{
			"common.appName": "应用-" + lang, "common.ok": "好",
		}),
		res("editor"): mustPack(t, version, lang, "editor", 1, map[string]string{
			"editor.title": "编辑器-" + lang, "editor.save": "保存-" + lang,
		}),
		res("panel"): mustPack(t, version, lang, "panel", 1, map[string]string{
			"panel.title": "面板-" + lang,
		}),
	}
}

func TestSwitchLanguage_CommitsCompleteSnapshotAndCaches(t *testing.T) {
	packs := happyPacks(t, "v1", "zh-CN")
	h := newTestHarness(t, okModuleFn(packs))

	var commits int
	h.loader.Subscribe(func(s *Snapshot) {
		commits++
		if s.Lang != "zh-CN" || s.Version != "v1" {
			t.Errorf("unexpected snapshot lang/version: %s@%s", s.Lang, s.Version)
		}
	})

	snap, err := h.loader.SwitchLanguage(context.Background(), "zh-CN", []string{"common", "editor", "panel"})
	if err != nil {
		t.Fatalf("SwitchLanguage: %v", err)
	}
	if snap.Report.Ready != 3 {
		t.Fatalf("want 3 ready, got report %+v", snap.Report)
	}
	for _, key := range []string{"common.appName", "editor.save", "panel.title"} {
		if snap.Dict[key] == "" {
			t.Errorf("snapshot missing key %s", key)
		}
	}
	if h.loader.Active() != snap {
		t.Fatal("Active must be the committed snapshot")
	}
	for _, resource := range h.fetch.CallResources() {
		if !strings.Contains(resource, "/v1/") {
			t.Errorf("module %s not pinned to manifest v1", resource)
		}
	}

	// Second switch reuses the versioned cache: no new HTTP requests.
	snap2, err := h.loader.SwitchLanguage(context.Background(), "zh-CN", []string{"common", "editor", "panel"})
	if err != nil {
		t.Fatalf("second SwitchLanguage: %v", err)
	}
	if snap2.Report.Cached != 3 {
		t.Fatalf("want 3 cached, got %+v", snap2.Report)
	}
	if got := h.fetch.CallCount(); got != 3 {
		t.Fatalf("cache must serve second switch; fetch calls=%d want 3", got)
	}
	if commits != 2 {
		t.Fatalf("subscriber commits=%d want 2", commits)
	}
}

func TestSwitch_NeverCommitsPartialNewLanguage(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	fn := func(ctx context.Context, req Request) (*Response, error) {
		if req.Kind == "manifest" {
			body, _ := json.Marshal(testManifest())
			return &Response{StatusCode: 200, Body: body}, nil
		}
		if req.Lang == "zh-CN" && req.Module == "common" {
			select {
			case entered <- struct{}{}:
			default:
			}
			<-release
		}
		p := mustPack(t, "v1", req.Lang, req.Module, 1, map[string]string{
			req.Module + ".marker": "MARKER-" + req.Lang,
		})
		return packResponse(p)
	}
	h := newTestHarness(t, fn)

	en, err := h.loader.SwitchLanguage(context.Background(), "en-US", []string{"common"})
	if err != nil {
		t.Fatal(err)
	}
	if en.Dict["common.marker"] != "MARKER-en-US" {
		t.Fatalf("english baseline wrong: %q", en.Dict["common.marker"])
	}

	done := make(chan *Snapshot, 1)
	go func() {
		s, err := h.loader.SwitchLanguage(context.Background(), "zh-CN", []string{"common", "editor"})
		if err != nil {
			t.Errorf("zh switch: %v", err)
		}
		done <- s
	}()

	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for zh common fetch")
	}

	// While the new switch is in flight, the active UI snapshot must remain
	// the complete old English one: no half-new dictionary is observable.
	active := h.loader.Active()
	if active.Lang != "en-US" {
		t.Fatalf("active snapshot changed during in-flight switch: %s", active.Lang)
	}
	if active.Dict["common.marker"] != "MARKER-en-US" {
		t.Fatalf("active dictionary mutated mid-switch: %q", active.Dict["common.marker"])
	}
	if _, zh := active.Dict["common.marker"]; zh && active.Lang == "zh-CN" {
		t.Fatal("zh content leaked into the old snapshot")
	}

	close(release)
	select {
	case zh := <-done:
		if zh.Lang != "zh-CN" || zh.Dict["common.marker"] != "MARKER-zh-CN" {
			t.Fatalf("zh snapshot incomplete: %+v", zh.Dict)
		}
		if zh.Modules["editor"].Status != StatusReady {
			t.Fatalf("editor should be ready after common unblocked: %s", zh.Modules["editor"].Status)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("zh switch did not complete")
	}
	if h.loader.Active().Lang != "zh-CN" {
		t.Fatal("final active snapshot must be zh-CN")
	}
}

func TestUnresolvedDependency_KeepsLoadPending(t *testing.T) {
	packs := happyPacks(t, "v1", "zh-CN")
	ghostRes := ResolveResource("langpack/{version}/{lang}/{module}.json", "v1", "zh-CN", "ghostdep")
	packs[ghostRes] = mustPack(t, "v1", "zh-CN", "ghostdep", 1, map[string]string{"ghostdep.x": "不应出现"})
	h := newTestHarness(t, okModuleFn(packs))

	snap, err := h.loader.SwitchLanguage(context.Background(), "zh-CN", []string{"common", "ghostdep"})
	if err != nil {
		t.Fatal(err)
	}
	g := snap.Modules["ghostdep"]
	if g == nil || g.Status != StatusPending || g.Code != CodeDepUnresolved {
		t.Fatalf("ghostdep must stay pending with DEPENDENCY_UNRESOLVED, got %+v", g)
	}
	if g.Source != SourceNone {
		t.Fatalf("unresolved module source must be empty, got %q", g.Source)
	}
	if _, ok := snap.Dict["ghostdep.x"]; ok {
		t.Fatal("pending module content must not enter the committed dictionary")
	}
	if snap.Report.Pending != 1 {
		t.Fatalf("report pending=%d want 1", snap.Report.Pending)
	}
	for _, resource := range h.fetch.CallResources() {
		if strings.Contains(resource, "ghostdep") || strings.Contains(resource, "missing-dep") {
			t.Fatalf("dependency-gated module must not be fetched: %s", resource)
		}
	}
	if !h.events.Has("module-pending", "ghostdep") {
		t.Fatal("expected module-pending event for ghostdep")
	}
}

func TestDependencyCycle_KeepsPending(t *testing.T) {
	h := newTestHarness(t, okModuleFn(map[string]*ModulePack{}))
	snap, err := h.loader.SwitchLanguage(context.Background(), "zh-CN", []string{"cycleA", "cycleB"})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"cycleA", "cycleB"} {
		st := snap.Modules[id]
		if st == nil || st.Status != StatusPending || st.Code != CodeDepCycle {
			t.Fatalf("%s must be pending DEPENDENCY_CYCLE, got %+v", id, st)
		}
	}
	for _, resource := range h.fetch.CallResources() {
		if strings.Contains(resource, "cycle") {
			t.Fatalf("cyclic modules must not be fetched: %s", resource)
		}
	}
}

func TestHardFailedDependency_KeepsDependentPending(t *testing.T) {
	fn := func(ctx context.Context, req Request) (*Response, error) {
		if req.Module == "parent-hard" {
			return nil, &FetchError{Code: CodeNotFound, Resource: req.Resource, Status: 404, Message: "parent missing"}
		}
		return packResponse(mustPack(t, "v1", req.Lang, req.Module, 1, map[string]string{req.Module + ".k": "x"}))
	}
	// No fallback for parent-hard/child-hard in the harness MapFallback.
	h := newTestHarness(t, fn)
	snap, err := h.loader.SwitchLanguage(context.Background(), "zh-CN", []string{"parent-hard", "child-hard"})
	if err != nil {
		t.Fatal(err)
	}
	parent := snap.Modules["parent-hard"]
	child := snap.Modules["child-hard"]
	if parent.Status != StatusFailed {
		t.Fatalf("parent must fail without fallback, got %s", parent.Status)
	}
	if child.Status != StatusPending || child.Code != CodeDepUnresolved {
		t.Fatalf("child must stay pending while dependency unresolved, got %+v", child)
	}
	for _, resource := range h.fetch.CallResources() {
		if strings.Contains(resource, "child-hard") {
			t.Fatal("dependent of a failed hard dependency must not be fetched")
		}
	}
}

func TestNoSource_DisplaysUnknown(t *testing.T) {
	h := newTestHarness(t, okModuleFn(map[string]*ModulePack{}))
	snap, err := h.loader.SwitchLanguage(context.Background(), "zh-CN", []string{"nosource"})
	if err != nil {
		t.Fatal(err)
	}
	st := snap.Modules["nosource"]
	if st.Status != StatusPending || st.Code != CodeNoSource {
		t.Fatalf("nosource state wrong: %+v", st)
	}
	if got := SourceDisplay(st.Source); got != "未知" {
		t.Fatalf("empty source display=%q want 未知", got)
	}
	if SourceDisplay(SourceUnknown) != "未知" || SourceDisplay(Source("")) != "未知" {
		t.Fatal("unknown/empty source must render 未知")
	}
}

func TestSingleModuleFailure_FallbackNamesResource(t *testing.T) {
	packs := happyPacks(t, "v1", "zh-CN")
	editorRes := ResolveResource("langpack/{version}/{lang}/{module}.json", "v1", "zh-CN", "editor")
	delete(packs, editorRes)
	fn := func(ctx context.Context, req Request) (*Response, error) {
		if req.Resource == editorRes {
			return nil, &FetchError{Code: CodeNotFound, Resource: editorRes, Status: 404, Message: "语言模块资源不存在"}
		}
		return okModuleFn(packs)(ctx, req)
	}
	h := newTestHarness(t, fn)

	snap, err := h.loader.SwitchLanguage(context.Background(), "zh-CN", []string{"common", "editor", "panel"})
	if err != nil {
		t.Fatal(err)
	}
	ed := snap.Modules["editor"]
	if ed.Status != StatusDegraded || ed.Source != SourceFallback {
		t.Fatalf("editor must be degraded via fallback, got status=%s source=%s", ed.Status, ed.Source)
	}
	if ed.Resource != editorRes {
		t.Fatalf("state must carry concrete resource name %q, got %q", editorRes, ed.Resource)
	}
	if ed.Keys["editor.save"] != "回退保存" || snap.Dict["editor.save"] != "回退保存" {
		t.Fatalf("fallback content not committed atomically: %q", snap.Dict["editor.save"])
	}
	if StatusDisplay(ed.Status) != "本地回退" || SourceDisplay(ed.Source) != "本地回退" {
		t.Fatal("fallback labels wrong")
	}
	if snap.Report.Degraded != 1 || snap.Report.Ready != 2 {
		t.Fatalf("report wrong: %+v", snap.Report)
	}
	if !h.events.Has("module-fallback", "editor") {
		t.Fatal("expected module-fallback event naming editor")
	}
}

func TestRetryFailed_RequestsOnlyFailedModule(t *testing.T) {
	var editorCalls int32
	fn := func(ctx context.Context, req Request) (*Response, error) {
		if req.Module == "editor" && req.Lang == "zh-CN" {
			n := atomic.AddInt32(&editorCalls, 1)
			if n == 1 {
				return nil, &FetchError{Code: CodeFetchFailed, Resource: req.Resource, Status: 500, Message: "injected failure"}
			}
			return packResponse(mustPack(t, "v1", "zh-CN", "editor", 2, map[string]string{
				"editor.save": "服务器保存-v2",
			}))
		}
		return packResponse(mustPack(t, "v1", req.Lang, req.Module, 1, map[string]string{
			req.Module + ".k": req.Module + "-ok",
		}))
	}
	h := newTestHarness(t, fn)

	snap1, err := h.loader.SwitchLanguage(context.Background(), "zh-CN", []string{"common", "editor", "panel"})
	if err != nil {
		t.Fatal(err)
	}
	if snap1.Modules["editor"].Status != StatusDegraded {
		t.Fatalf("editor should be degraded first, got %s", snap1.Modules["editor"].Status)
	}
	before := h.fetch.CallCount()

	snap2, err := h.loader.RetryFailed(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	newCalls := h.fetch.CallResources()[before:]
	if len(newCalls) != 1 || !strings.Contains(newCalls[0], "/zh-CN/editor.json") {
		t.Fatalf("retry must fetch only editor, got %v", newCalls)
	}
	ed := snap2.Modules["editor"]
	if ed.Status != StatusReady || ed.Source != SourceServer {
		t.Fatalf("editor should recover to server, got %s/%s", ed.Status, ed.Source)
	}
	if ed.Keys["editor.save"] != "服务器保存-v2" {
		t.Fatalf("recovered content wrong: %q", ed.Keys["editor.save"])
	}
	if ed.Attempts != 2 {
		t.Fatalf("attempts=%d want 2", ed.Attempts)
	}
	if snap2.Dict["editor.save"] != "服务器保存-v2" {
		t.Fatal("new snapshot must expose recovered editor atomically")
	}
}

func TestRetry_StillFailingStaysFallback(t *testing.T) {
	fn := func(ctx context.Context, req Request) (*Response, error) {
		if req.Module == "panel" {
			return nil, &FetchError{Code: CodeNotFound, Resource: req.Resource, Status: 404, Message: "panel missing"}
		}
		return packResponse(mustPack(t, "v1", req.Lang, req.Module, 1, map[string]string{req.Module + ".k": "ok"}))
	}
	h := newTestHarness(t, fn)
	snap1, _ := h.loader.SwitchLanguage(context.Background(), "zh-CN", []string{"common", "panel"})
	if snap1.Modules["panel"].Status != StatusDegraded {
		t.Fatal("panel should use fallback")
	}
	snap2, err := h.loader.RetryFailed(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	panel := snap2.Modules["panel"]
	if panel.Status != StatusDegraded || panel.Attempts != 2 {
		t.Fatalf("persistent failure should remain degraded with attempts=2, got %+v", panel)
	}
	if snap2.Dict["panel.title"] != "回退面板" {
		t.Fatal("fallback content must remain available during repeated failure")
	}
}
