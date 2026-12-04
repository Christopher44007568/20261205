package formerr_test

import (
	"strings"
	"testing"

	"formerr/internal/formerr"
	"formerr/internal/i18n"
)

// sampleError is the SAME logical error rendered in every language: code and
// parameters are identical; only the locale changes.
func sameEmailError() formerr.ErrorRecord {
	return formerr.ErrorRecord{
		ID:       "err-email-1",
		Field:    "email",
		Code:     "validation.email",
		Params:   i18n.Params{},
		Severity: formerr.SeverityError,
		SourceID: "source-validation",
	}
}

// TestSameError_FieldAndFocusIdenticalAcrossLocales proves requirement:
// one error in zh-CN/en-US/ja-JP keeps the same field anchor and focus target,
// while the localized message actually changes.
func TestSameError_FieldAndFocusIdenticalAcrossLocales(t *testing.T) {
	presenter := formerr.NewPresenter()
	locales := []string{"zh-CN", "en-US", "ja-JP"}

	var first *formerr.Presentation
	messages := make(map[string]string, len(locales))
	for _, locale := range locales {
		presentation, err := presenter.Render(locale, []formerr.ErrorRecord{sameEmailError()})
		if err != nil {
			t.Fatalf("Render(%s): %v", locale, err)
		}
		if len(presentation.Fields) != 1 {
			t.Fatalf("%s: fields = %d", locale, len(presentation.Fields))
		}
		field := presentation.Fields[0]
		if field.Field != "email" || field.ElementID != "field-email" || field.Focus != "#field-email" {
			t.Errorf("%s: anchor = %s/%s/%s", locale, field.Field, field.ElementID, field.Focus)
		}
		if presentation.Focus == nil || presentation.Focus.Field != "email" || presentation.Focus.Selector != "#field-email" {
			t.Errorf("%s: focus = %+v", locale, presentation.Focus)
		}
		if field.Message == "" || field.Message == string(sameEmailError().Code) {
			t.Errorf("%s: message not localized: %q", locale, field.Message)
		}
		messages[locale] = field.Message
		if first == nil {
			first = presentation
			continue
		}
		if presentation.Focus.Selector != first.Focus.Selector ||
			presentation.Focus.Field != first.Focus.Field ||
			presentation.Order[0] != first.Order[0] {
			t.Errorf("%s focus/order drifted: %+v vs %+v", locale, presentation.Focus, first.Focus)
		}
	}
	if messages["zh-CN"] == messages["en-US"] || messages["en-US"] == messages["ja-JP"] || messages["zh-CN"] == messages["ja-JP"] {
		t.Errorf("messages should differ across locales: %#v", messages)
	}
	if !strings.Contains(messages["zh-CN"], "邮箱") {
		t.Errorf("zh message should mention 邮箱: %q", messages["zh-CN"])
	}
	if !strings.Contains(messages["en-US"], "email") {
		t.Errorf("en message should mention email: %q", messages["en-US"])
	}
	if !strings.Contains(messages["ja-JP"], "メール") {
		t.Errorf("ja message should mention メール: %q", messages["ja-JP"])
	}
}

// TestCodeAndParamsStoredSeparately verifies the error fact keeps code and
// params as distinct JSON fields and interpolation uses the params.
func TestCodeAndParamsStoredSeparately(t *testing.T) {
	record := formerr.ErrorRecord{
		ID:     "err-len",
		Field:  "name",
		Code:   "validation.min_length",
		Params: i18n.Params{"min": 8, "actual": 3},
	}
	presenter := formerr.NewPresenter()
	presentation, err := presenter.Render("zh-CN", []formerr.ErrorRecord{record})
	if err != nil {
		t.Fatal(err)
	}
	message := presentation.Fields[0].Message
	if !strings.Contains(message, "8") || !strings.Contains(message, "3") {
		t.Errorf("interpolated message missing params: %q", message)
	}
	view := presentation.Fields[0].Errors[0]
	if view.Code != "validation.min_length" {
		t.Errorf("code not preserved: %q", view.Code)
	}
	if view.Params["min"] != 8 || view.Params["actual"] != 3 {
		t.Errorf("params not preserved separately: %#v", view.Params)
	}
}

// TestUnknownCode_DiagnosticFallback ensures an unknown code never yields an
// empty/raw result and the fallback carries field, language and raw params.
func TestUnknownCode_DiagnosticFallback(t *testing.T) {
	record := formerr.ErrorRecord{
		ID:     "err-unknown",
		Field:  "phone",
		Code:   "some.new.error_code",
		Params: i18n.Params{"region": "CN", "digits": 11, "tags": []string{"a", "b"}},
	}
	presenter := formerr.NewPresenter()

	for _, locale := range []string{"zh-CN", "en-US", "ja-JP"} {
		presentation, err := presenter.Render(locale, []formerr.ErrorRecord{record})
		if err != nil {
			t.Fatalf("%s: %v", locale, err)
		}
		field := presentation.Fields[0]
		if !field.Errors[0].Unknown {
			t.Errorf("%s: expected Unknown flag", locale)
		}
		message := field.Message
		for _, want := range []string{
			"some.new.error_code", // raw code
			"phone",               // field
			locale,                // language
			`"region":"CN"`,       // raw params JSON
			"11",
		} {
			if !strings.Contains(message, want) {
				t.Errorf("%s fallback message %q missing %q", locale, message, want)
			}
		}
		if len(presentation.Diagnostics) != 1 {
			t.Fatalf("%s diagnostics = %d", locale, len(presentation.Diagnostics))
		}
		diag := presentation.Diagnostics[0]
		if diag.Field != "phone" || diag.Locale != locale || diag.Code != "some.new.error_code" || diag.Reason != "unknown_error_code" {
			t.Errorf("%s bad diagnostic: %+v", locale, diag)
		}
		if diag.Params["region"] != "CN" {
			t.Errorf("%s diagnostic raw params lost: %#v", locale, diag.Params)
		}
		// Anchor is still stable even for an unknown code.
		if field.Focus != "#field-phone" {
			t.Errorf("%s focus = %q", locale, field.Focus)
		}
	}
}

// TestUnknownLocaleFallsBackToUsableCatalog verifies graceful locale handling.
func TestUnknownLocaleFallsBack(t *testing.T) {
	presenter := formerr.NewPresenter()
	presentation, err := presenter.Render("fr-FR", []formerr.ErrorRecord{sameEmailError()})
	if err != nil {
		t.Fatal(err)
	}
	if presentation.Locale != "en-US" {
		t.Errorf("canonical locale = %q, want en-US", presentation.Locale)
	}
	if !strings.Contains(presentation.Fields[0].Message, "valid email") {
		t.Errorf("fallback message unexpected: %q", presentation.Fields[0].Message)
	}
}

// TestCustomCatalogProviderExceptionBranch uses a stub provider that fails and
// verifies the presenter degrades to bundled catalogs instead of erroring.
func TestPresenterDegradesWhenProviderFails(t *testing.T) {
	presenter := formerr.NewPresenter(formerr.WithCatalogProvider(&failingProvider{}))
	presentation, err := presenter.Render("ja-JP", []formerr.ErrorRecord{sameEmailError()})
	if err != nil {
		t.Fatalf("presenter should degrade, got error: %v", err)
	}
	if !strings.Contains(presentation.Fields[0].Message, "メール") {
		t.Errorf("expected ja fallback message, got %q", presentation.Fields[0].Message)
	}
}

// failingProvider is a Go interface stub for i18n.CatalogProvider that always
// takes the exceptional branch.
type failingProvider struct{ calls int }

func (p *failingProvider) Catalog(locale string) (*i18n.Catalog, error) {
	p.calls++
	return nil, &stubError{msg: "stub catalog unavailable for " + locale}
}

type stubError struct{ msg string }

func (e *stubError) Error() string { return e.msg }
