package render_test

import (
	"strings"
	"testing"

	"formerr/internal/formerr"
	"formerr/internal/i18n"
	"formerr/internal/render"
)

func demoPresentation(t *testing.T, locale string) *formerr.Presentation {
	t.Helper()
	presenter := formerr.NewPresenter()
	records := []formerr.ErrorRecord{
		{ID: "e1", Field: "email", Code: "validation.email", Severity: formerr.SeverityError},
		{ID: "e2", Field: "phone", Code: "unknown.code.demo", Params: i18n.Params{"region": "CN", "digits": 11}, Severity: formerr.SeverityError},
	}
	presentation, err := presenter.Render(locale, records)
	if err != nil {
		t.Fatalf("Render(%s): %v", locale, err)
	}
	return presentation
}

// TestHTML_SameAnchorsAndFocusAcrossLocales verifies the rendered DOM keeps
// the same field ids/data-field attributes and autofocus target in all three
// languages while message text changes.
func TestHTML_SameAnchorsAndFocusAcrossLocales(t *testing.T) {
	data := formerr.FormData{"email": "bad-email", "phone": "13800000000"}
	rendered := make(map[string]string)
	for _, locale := range i18n.SupportedLocales {
		htmlPage, err := render.RenderHTML(demoPresentation(t, locale), data)
		if err != nil {
			t.Fatalf("RenderHTML(%s): %v", locale, err)
		}
		rendered[locale] = htmlPage

		for _, anchor := range []string{
			`data-field="email"`,
			`id="field-email"`,
			`data-field="phone"`,
			`id="field-phone"`,
			`id="error-field-email"`,
			`role="alert"`,
			`autofocus data-autofocus="true"`,
			`<html lang="` + locale + `">`,
		} {
			if !strings.Contains(htmlPage, anchor) {
				t.Errorf("%s HTML missing anchor %q", locale, anchor)
			}
		}
		// The focused input is always email (first/highest severity field).
		focusIndex := strings.Index(htmlPage, `autofocus data-autofocus="true"`)
		emailInputIndex := strings.Index(htmlPage, `id="field-email"`)
		if focusIndex < 0 || emailInputIndex < 0 || focusIndex < emailInputIndex {
			t.Errorf("%s autofocus not attached to email input", locale)
		}
		// Form data is echoed unchanged in every language.
		if !strings.Contains(htmlPage, `value="bad-email"`) {
			t.Errorf("%s lost email form value", locale)
		}
		if !strings.Contains(htmlPage, `value="13800000000"`) {
			t.Errorf("%s lost phone form value", locale)
		}
		// Unknown code diagnostic is visible with code/field/locale/params.
		for _, want := range []string{"unknown.code.demo", "phone", locale, "region", "CN"} {
			if !strings.Contains(htmlPage, want) {
				t.Errorf("%s diagnostic HTML missing %q", locale, want)
			}
		}
	}
	if rendered["zh-CN"] == rendered["en-US"] || rendered["en-US"] == rendered["ja-JP"] {
		t.Fatal("HTML pages should differ by localized content")
	}
	if !strings.Contains(rendered["zh-CN"], "有效") {
		t.Error("zh page missing localized email message")
	}
	if !strings.Contains(rendered["en-US"], "valid email") {
		t.Error("en page missing localized email message")
	}
	if !strings.Contains(rendered["ja-JP"], "メール") {
		t.Error("ja page missing localized email message")
	}
}

func TestHTML_EmptyPresentationRendersForm(t *testing.T) {
	presenter := formerr.NewPresenter()
	presentation, err := presenter.Render("en-US", nil)
	if err != nil {
		t.Fatal(err)
	}
	page, err := render.RenderHTML(presentation, formerr.FormData{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(page, `id="feedback-form"`) || !strings.Contains(page, "0 error") {
		t.Errorf("empty form page unexpected: %s", page)
	}
	if strings.Contains(page, "autofocus") {
		t.Error("no focus should be emitted without errors")
	}
}
