package langpack

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// repoTestdata locates the repository-root testdata directory from the package
// working directory (go test runs with cwd = internal/langpack).
func repoTestdata(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs("../../testdata")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "packs", "manifest.v2.json")); err != nil {
		t.Skipf("repository fixtures not found at %s: %v", dir, err)
	}
	return dir
}

func TestGeneratedFallbackDir_LoadsAllLanguagesAndModules(t *testing.T) {
	root := repoTestdata(t)
	fb, err := LoadFallbackDir(filepath.Join(root, "fallback"))
	if err != nil {
		t.Fatalf("LoadFallbackDir: %v", err)
	}
	for _, lang := range []string{"zh-CN", "en-US", "ja-JP"} {
		mods, ok := fb[lang]
		if !ok {
			t.Fatalf("fallback missing language %s", lang)
		}
		for _, id := range []string{"common", "editor", "panel", "reports"} {
			fm, ok := mods[id]
			if !ok {
				t.Errorf("fallback %s/%s missing", lang, id)
				continue
			}
			if len(fm.Strings) == 0 {
				t.Errorf("fallback %s/%s has no strings", lang, id)
			}
			if fm.Revision != 1 {
				t.Errorf("fallback %s/%s revision=%d want 1", lang, id, fm.Revision)
			}
		}
		if got := fb["zh-CN"]["editor"].Strings["editor.save"]; got != "保存文稿" {
			t.Errorf("zh editor fallback baseline changed: %q", got)
		}
	}
}

func TestLoader_WithGeneratedFallback_AllModulesDegraded(t *testing.T) {
	root := repoTestdata(t)
	fb, err := LoadFallbackDir(filepath.Join(root, "fallback"))
	if err != nil {
		t.Fatal(err)
	}
	// Fetcher fails every module resource; the loader must fall back to the
	// generated local packs and still commit a complete zh-CN dictionary.
	fn := func(ctx context.Context, req Request) (*Response, error) {
		return nil, &FetchError{Code: CodeNotFound, Resource: req.Resource, Status: 404, Message: "offline"}
	}
	rec := &eventRecorder{}
	l := NewLoader(Options{
		BaseURL:  "http://mock.local",
		Fetcher:  NewFuncFetcher(fn),
		Cache:    NewVersionedCache(),
		Fallback: fb,
		OnEvent:  rec.record,
	})
	m := testManifest()
	// Restrict to the four real modules that have fallback content.
	m.Modules = m.Modules[:3] // common, editor, panel (first three descriptors)
	l.mu.Lock()
	l.manifest = m
	l.mu.Unlock()

	snap, err := l.SwitchLanguage(context.Background(), "zh-CN", []string{"common", "editor", "panel"})
	if err != nil {
		t.Fatal(err)
	}
	if snap.Report.Degraded != 3 {
		t.Fatalf("want 3 degraded, report=%+v", snap.Report)
	}
	for _, key := range []string{"common.appName", "editor.save", "panel.heading"} {
		if snap.Dict[key] == "" {
			t.Errorf("fallback snapshot missing %s", key)
		}
	}
	if snap.Dict["editor.save"] != "保存文稿" {
		t.Fatalf("expected v1 baseline fallback wording, got %q", snap.Dict["editor.save"])
	}
}

func TestVersionMismatchResponse_TriggersFallback(t *testing.T) {
	editorRes := ResolveResource("langpack/{version}/{lang}/{module}.json", "v1", "zh-CN", "editor")
	fn := func(ctx context.Context, req Request) (*Response, error) {
		if req.Resource == editorRes {
			// Server echoes a different manifest version than the pinned one.
			p := mustPack(t, "v999", "zh-CN", "editor", 9, map[string]string{"editor.save": "错版本"})
			return packResponse(p)
		}
		return packResponse(mustPack(t, "v1", req.Lang, req.Module, 1, map[string]string{req.Module + ".k": "ok"}))
	}
	h := newTestHarness(t, fn)
	snap, err := h.loader.SwitchLanguage(context.Background(), "zh-CN", []string{"common", "editor"})
	if err != nil {
		t.Fatal(err)
	}
	ed := snap.Modules["editor"]
	if ed.Status != StatusDegraded || ed.Code != CodeVersionMismatch {
		t.Fatalf("version mismatch must route to fallback with code, got status=%s code=%s", ed.Status, ed.Code)
	}
	if snap.Dict["editor.save"] != "回退保存" {
		t.Fatalf("mismatched content must not be committed; fallback expected, got %q", snap.Dict["editor.save"])
	}
}
