package langpack

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"
)

func manifestWithVersion(version string) *Manifest {
	m := testManifest()
	m.Version = version
	return m
}

func TestCache_InvalidatedWhenManifestVersionUpdates(t *testing.T) {
	v1Res := ResolveResource("langpack/{version}/{lang}/{module}.json", "v1", "zh-CN", "common")
	v2Res := ResolveResource("langpack/{version}/{lang}/{module}.json", "v2", "zh-CN", "common")
	packs := map[string]*ModulePack{
		v1Res: mustPack(t, "v1", "zh-CN", "common", 1, map[string]string{"common.appName": "v1名称"}),
		v2Res: mustPack(t, "v2", "zh-CN", "common", 2, map[string]string{"common.appName": "v2名称"}),
	}
	fn := func(ctx context.Context, req Request) (*Response, error) {
		if req.Kind == "manifest" {
			m := manifestWithVersion(req.Version)
			if req.Version == "" {
				m = manifestWithVersion("v2")
			}
			body, _ := json.Marshal(m)
			return &Response{StatusCode: 200, Body: body}, nil
		}
		if p, ok := packs[req.Resource]; ok {
			return packResponse(p)
		}
		return nil, &FetchError{Code: CodeNotFound, Resource: req.Resource, Status: 404, Message: "missing"}
	}
	h := newTestHarness(t, fn)

	if _, err := h.loader.SwitchLanguage(context.Background(), "zh-CN", []string{"common"}); err != nil {
		t.Fatal(err)
	}
	if h.loader.Cache().Len() != 1 {
		t.Fatal("v1 entry should be cached")
	}
	if got := h.loader.Cache().InvalidateVersion("v1"); got != 1 {
		t.Fatalf("explicit invalidation removed=%d want 1", got)
	}
	// Re-populate v1 so the switch-version path performs its own invalidation.
	h.loader.Cache().Set("zh-CN", "common", "v1", packs[v1Res], fixedNow)

	snap, err := h.loader.SwitchManifestVersion(context.Background(), "v2", "zh-CN", []string{"common"})
	if err != nil {
		t.Fatalf("SwitchManifestVersion: %v", err)
	}
	if snap.Version != "v2" || snap.Dict["common.appName"] != "v2名称" {
		t.Fatalf("v2 snapshot wrong: version=%s dict=%+v", snap.Version, snap.Dict)
	}
	if h.loader.Cache().Len() != 1 {
		t.Fatalf("after version update only v2 entry should remain, len=%d", h.loader.Cache().Len())
	}
	if _, ok := h.loader.Cache().Get("zh-CN", "common", "v1"); ok {
		t.Fatal("old v1 module must be invalidated after cache version update")
	}
	if _, ok := h.loader.Cache().Get("zh-CN", "common", "v2"); !ok {
		t.Fatal("v2 module must be cached")
	}
	resources := h.fetch.CallResources()
	var sawV1, sawV2 bool
	for _, r := range resources {
		if contains(r, "/v1/") {
			sawV1 = true
		}
		if contains(r, "/v2/") {
			sawV2 = true
		}
	}
	if !sawV1 || !sawV2 {
		t.Fatalf("expected v1 then v2 fetches, got %v", resources)
	}
	if !h.events.Has("cache-invalidate", "") {
		t.Fatal("expected cache-invalidate event")
	}
}

func TestConcurrentSwitches_OnlyNewestCommits(t *testing.T) {
	zhEntered := make(chan struct{}, 1)
	releaseZh := make(chan struct{})
	fn := func(ctx context.Context, req Request) (*Response, error) {
		if req.Lang == "zh-CN" {
			select {
			case zhEntered <- struct{}{}:
			default:
			}
			<-releaseZh
		}
		p := mustPack(t, "v1", req.Lang, req.Module, 1, map[string]string{
			req.Module + ".marker": "LANG-" + req.Lang,
		})
		return packResponse(p)
	}
	h := newTestHarness(t, fn)
	ctx := context.Background()

	zhDone := make(chan *Snapshot, 1)
	go func() {
		s, _ := h.loader.SwitchLanguage(ctx, "zh-CN", []string{"common"})
		zhDone <- s
	}()
	<-zhEntered

	// English switch completes immediately and becomes the active snapshot.
	en, err := h.loader.SwitchLanguage(ctx, "en-US", []string{"common"})
	if err != nil {
		t.Fatal(err)
	}
	if en.Lang != "en-US" {
		t.Fatal("en switch should be the latest run")
	}
	if h.loader.Active().Lang != "en-US" {
		t.Fatal("en must be active while zh is still blocked")
	}

	close(releaseZh)
	select {
	case zh := <-zhDone:
		if zh.Lang != "zh-CN" {
			t.Fatal("zh caller still receives its own snapshot")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("zh run did not finish")
	}
	// The stale zh run must not overwrite the newer en commit.
	if active := h.loader.Active(); active.Lang != "en-US" {
		t.Fatalf("stale zh run overwrote active snapshot: %s", active.Lang)
	}
}

func TestLoader_ConcurrentRetriesAndSwitches_RaceSafe(t *testing.T) {
	fn := func(ctx context.Context, req Request) (*Response, error) {
		p := mustPack(t, "v1", req.Lang, req.Module, 1, map[string]string{req.Module + ".k": "v"})
		return packResponse(p)
	}
	h := newTestHarness(t, fn)
	ctx := context.Background()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			lang := []string{"zh-CN", "en-US", "ja-JP"}[i%3]
			_, _ = h.loader.SwitchLanguage(ctx, lang, []string{"common", "editor"})
		}(i)
	}
	wg.Wait()

	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = h.loader.RetryFailed(ctx)
		}()
	}
	wg.Wait()

	if active := h.loader.Active(); active == nil || len(active.Dict) == 0 {
		t.Fatal("active snapshot must be present after concurrent runs")
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
