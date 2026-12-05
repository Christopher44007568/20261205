package langpack

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"
)

var fixedNow = time.Date(2026, 12, 5, 2, 0, 0, 0, time.UTC)

// FuncFetcher is a mutex-safe scripted Fetcher with a call log.
type FuncFetcher struct {
	mu      sync.Mutex
	fn      func(ctx context.Context, req Request) (*Response, error)
	calls   []Request
	results map[string]*ModulePack
}

func NewFuncFetcher(fn func(ctx context.Context, req Request) (*Response, error)) *FuncFetcher {
	return &FuncFetcher{fn: fn, results: map[string]*ModulePack{}}
}

func (f *FuncFetcher) Fetch(ctx context.Context, req Request) (*Response, error) {
	f.mu.Lock()
	f.calls = append(f.calls, req)
	f.mu.Unlock()
	return f.fn(ctx, req)
}

func (f *FuncFetcher) CallResources() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.calls))
	for i, c := range f.calls {
		out[i] = c.Resource
	}
	return out
}

func (f *FuncFetcher) CallCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func jsonResponse(t *testing.T, status int, v any) *Response {
	t.Helper()
	body, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal response: %v", err)
	}
	h := http.Header{}
	h.Set("Content-Type", "application/json")
	return &Response{StatusCode: status, Header: h, Body: body}
}

func packResponse(p *ModulePack) (*Response, error) {
	body, _ := json.Marshal(p)
	resp := &Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: body}
	resp.Header.Set("Content-Type", "application/json")
	resp.Header.Set("X-LangPack-Version", p.ManifestVersion)
	resp.Header.Set("X-Resource-Name", p.Resource)
	return resp, nil
}

func failResponse(resource, code, message string, status int) (*Response, error) {
	return nil, &FetchError{Code: code, Resource: resource, Status: status, Message: message}
}

func mustPack(t *testing.T, version, lang, id string, rev int64, keys map[string]string) *ModulePack {
	t.Helper()
	resource := ResolveResource("langpack/{version}/{lang}/{module}.json", version, lang, id)
	return &ModulePack{
		Schema:          "langpack-module/v1",
		Resource:        resource,
		Lang:            lang,
		Module:          id,
		ManifestVersion: version,
		Revision:        rev,
		Strings:         keys,
	}
}

func testManifest() *Manifest {
	return &Manifest{
		Schema:      "langpack-manifest/v1",
		Version:     "v1",
		DefaultLang: "zh-CN",
		Languages:   []Language{{Code: "zh-CN"}, {Code: "en-US"}, {Code: "ja-JP"}},
		Modules: []ModuleDescriptor{
			{ID: "common", Resource: "langpack/{version}/{lang}/{module}.json"},
			{ID: "editor", DependsOn: []string{"common"}, Resource: "langpack/{version}/{lang}/{module}.json"},
			{ID: "panel", DependsOn: []string{"common"}, Resource: "langpack/{version}/{lang}/{module}.json"},
			{ID: "chain", DependsOn: []string{"a"}, Resource: "langpack/{version}/{lang}/{module}.json"},
			{ID: "a", DependsOn: []string{"b"}, Resource: "langpack/{version}/{lang}/{module}.json"},
			{ID: "b", Resource: "langpack/{version}/{lang}/{module}.json"},
			{ID: "ghostdep", DependsOn: []string{"missing-dep"}, Resource: "langpack/{version}/{lang}/{module}.json"},
			{ID: "cycleA", DependsOn: []string{"cycleB"}, Resource: "langpack/{version}/{lang}/{module}.json"},
			{ID: "cycleB", DependsOn: []string{"cycleA"}, Resource: "langpack/{version}/{lang}/{module}.json"},
			{ID: "child-hard", DependsOn: []string{"parent-hard"}, Resource: "langpack/{version}/{lang}/{module}.json"},
			{ID: "parent-hard", Resource: "langpack/{version}/{lang}/{module}.json"},
			{ID: "nosource", Resource: ""},
		},
	}
}

type testHarness struct {
	t        *testing.T
	loader   *Loader
	fetch    *FuncFetcher
	fallback MapFallback
	events   *eventRecorder
}

type eventRecorder struct {
	mu     sync.Mutex
	events []Event
}

func (r *eventRecorder) record(e Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, e)
}

func (r *eventRecorder) Types() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.events))
	for i, e := range r.events {
		out[i] = e.Type
	}
	return out
}

func (r *eventRecorder) Has(typ, module string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.events {
		if e.Type == typ && (module == "" || e.Module == module) {
			return true
		}
	}
	return false
}

func newTestHarness(t *testing.T, fn func(ctx context.Context, req Request) (*Response, error)) *testHarness {
	t.Helper()
	rec := &eventRecorder{}
	fb := MapFallback{
		"zh-CN": {
			"common": {Revision: 1, Strings: map[string]string{"common.appName": "本地通用"}},
			"editor": {Revision: 1, Strings: map[string]string{"editor.save": "回退保存", "editor.title": "回退编辑器"}},
			"panel":  {Revision: 1, Strings: map[string]string{"panel.title": "回退面板"}},
		},
		"en-US": {
			"common": {Revision: 1, Strings: map[string]string{"common.appName": "Local Common"}},
			"editor": {Revision: 1, Strings: map[string]string{"editor.save": "Fallback Save"}},
		},
	}
	fetch := NewFuncFetcher(fn)
	l := NewLoader(Options{
		BaseURL:  "http://mock.local",
		Fetcher:  fetch,
		Cache:    NewVersionedCache(),
		Fallback: fb,
		Unmerged: NewUnmergedStore(),
		Now:      func() time.Time { return fixedNow },
		OnEvent:  rec.record,
	})
	l.mu.Lock()
	l.manifest = testManifest()
	l.mu.Unlock()
	return &testHarness{t: t, loader: l, fetch: fetch, fallback: fb, events: rec}
}

// okModuleFn serves packs from a map keyed by resource.
func okModuleFn(packs map[string]*ModulePack) func(context.Context, Request) (*Response, error) {
	return func(ctx context.Context, req Request) (*Response, error) {
		if req.Kind == "manifest" {
			body, _ := json.Marshal(testManifest())
			return &Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: body}, nil
		}
		p, ok := packs[req.Resource]
		if !ok {
			return nil, &FetchError{Code: CodeNotFound, Resource: req.Resource, Status: 404, Message: "not found"}
		}
		return packResponse(p)
	}
}
