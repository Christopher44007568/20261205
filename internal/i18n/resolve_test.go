package i18n_test

import (
	"errors"
	"testing"

	"formerr/internal/i18n"
)

// stubLoader is a Go interface stub for i18n.CatalogLoader. It scripts the
// exceptional branch: callers can make Load return an error (or an
// incompatible catalog) while candidate catalogs are supplied separately.
type stubLoader struct {
	catalog *i18n.Catalog
	err     error
	calls   int
}

func (s *stubLoader) Load(locale string) (*i18n.Catalog, error) {
	s.calls++
	return s.catalog, s.err
}

func candidate(locale, version string) *i18n.Catalog {
	return &i18n.Catalog{
		Locale:        locale,
		SchemaVersion: version,
		Messages:      map[i18n.Code]string{"stub.code": "candidate " + version},
	}
}

// TestStubExceptionBranchReturnsCandidates covers the requirement that Go
// interface stubs return candidates for the exception branch and that the
// resolver picks among them using version comparison.
func TestStubExceptionBranchReturnsCandidates(t *testing.T) {
	required, err := i18n.ParseVersion("1.1.0")
	if err != nil {
		t.Fatal(err)
	}

	primaryErr := errors.New("catalog source unavailable (simulated exception)")
	stub := &stubLoader{err: primaryErr}
	candidates := []*i18n.Catalog{
		candidate("en-US", "1.0.0"),  // too old for required 1.1.0
		candidate("en-US", "1.2.0"),  // newest compatible
		candidate("en-US", "1.10.0"), // numeric comparison beats 1.2.0
		candidate("en-US", "2.0.0"),  // wrong major
		candidate("ja-JP", "1.9.0"),  // locale mismatch
		nil,
	}

	selection, err := i18n.ResolveCatalog("en-US", stub, candidates, required)
	if err != nil {
		t.Fatalf("ResolveCatalog returned error: %v", err)
	}
	if stub.calls != 1 {
		t.Errorf("primary loader calls = %d, want 1", stub.calls)
	}
	if selection.Selected != "candidate" {
		t.Errorf("Selected = %q, want candidate", selection.Selected)
	}
	if selection.Catalog.SchemaVersion != "1.10.0" {
		t.Errorf("selected version = %q, want 1.10.0 (highest compatible)", selection.Catalog.SchemaVersion)
	}
	// One primary attempt plus one attempt per non-nil candidate (the nil
	// candidate is skipped before recording an attempt).
	if len(selection.Attempts) != 1+len(candidates)-1 {
		t.Errorf("attempts = %d, want %d", len(selection.Attempts), 1+len(candidates)-1)
	}
}

func TestPrimaryCompatibleWinsWithoutCandidates(t *testing.T) {
	required := i18n.Version{Major: 1, Minor: 0, Patch: 0}
	stub := &stubLoader{catalog: candidate("zh-CN", "1.4.2")}
	selection, err := i18n.ResolveCatalog("zh-CN", stub, []*i18n.Catalog{}, required)
	if err != nil {
		t.Fatal(err)
	}
	if selection.Selected != "primary" || selection.Catalog.SchemaVersion != "1.4.2" {
		t.Errorf("unexpected selection: %s %s", selection.Selected, selection.Catalog.SchemaVersion)
	}
}

func TestAllCandidatesIncompatibleReturnsError(t *testing.T) {
	required := i18n.Version{Major: 2, Minor: 0, Patch: 0}
	stub := &stubLoader{err: errors.New("boom")}
	candidates := []*i18n.Catalog{candidate("en-US", "1.9.0")}
	_, err := i18n.ResolveCatalog("en-US", stub, candidates, required)
	if !errors.Is(err, i18n.ErrNoCompatibleCatalog) {
		t.Fatalf("err = %v, want ErrNoCompatibleCatalog", err)
	}
}

func TestEmbeddedCatalogsLoadAndRenderThreeLocales(t *testing.T) {
	embedded, err := i18n.LoadEmbedded()
	if err != nil {
		t.Fatalf("LoadEmbedded: %v", err)
	}
	for _, locale := range i18n.SupportedLocales {
		catalog, err := embedded.Catalog(locale)
		if err != nil {
			t.Fatalf("Catalog(%s): %v", locale, err)
		}
		message, ok := catalog.Messages[i18n.Code("validation.email")]
		if !ok || message == "" {
			t.Errorf("%s missing validation.email", locale)
		}
		rendered, _, missing := catalog.Render("validation.min_length", i18n.Params{"min": 8, "actual": 5})
		if len(missing) != 0 {
			t.Errorf("%s missing params %v", locale, missing)
		}
		if rendered == "" || rendered == "validation.min_length" {
			t.Errorf("%s bad render: %q", locale, rendered)
		}
	}
	if got := i18n.NormalizeLocale("zh_HANS"); got != "zh-CN" {
		t.Errorf("NormalizeLocale(zh_HANS) = %q", got)
	}
	if got := i18n.NormalizeLocale("fr-FR"); got != "en-US" {
		t.Errorf("NormalizeLocale(fr-FR) = %q, want en-US fallback", got)
	}
}

func TestInterpolateAndParamsJSON(t *testing.T) {
	message, missing := i18n.Interpolate("hi {name}, you have {count} items", i18n.Params{"name": "Ada", "count": 3})
	if message != "hi Ada, you have 3 items" || len(missing) != 0 {
		t.Errorf("interpolate = %q missing=%v", message, missing)
	}
	message, missing = i18n.Interpolate("{a}-{b}", i18n.Params{"a": "x"})
	if message != "x-{b}" || len(missing) != 1 || missing[0] != "b" {
		t.Errorf("partial interpolate = %q missing=%v", message, missing)
	}
	raw := i18n.ParamsJSON(i18n.Params{"code": "X", "n": 2, "ok": true})
	if raw != `{"code":"X","n":2,"ok":true}` {
		t.Errorf("ParamsJSON = %q", raw)
	}
}
