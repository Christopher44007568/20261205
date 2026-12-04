package formerr_test

import (
	"reflect"
	"testing"

	"formerr/internal/formerr"
	"formerr/internal/i18n"
)

// TestLanguageSwitch_KeepsFieldAndFormData is the requirement that after the
// user switches language the same error locates the same field and the form
// data is unchanged by message updates.
func TestLanguageSwitch_KeepsFieldAndFormData(t *testing.T) {
	presenter := formerr.NewPresenter()
	data := formerr.FormData{
		"email": "not-an-email",
		"name":  "张三",
		"age":   17,
	}
	records := []formerr.ErrorRecord{
		{ID: "r1", Field: "email", Code: "validation.email", Severity: formerr.SeverityError},
		{ID: "r2", Field: "name", Code: "validation.required", Severity: formerr.SeverityWarning},
	}
	session := formerr.NewFormSession(presenter, "zh-CN", data, records)

	before := session.Data()
	zh, err := session.Present()
	if err != nil {
		t.Fatal(err)
	}
	if zh.Focus.Field != "email" || zh.Focus.Selector != "#field-email" {
		t.Fatalf("zh focus = %+v", zh.Focus)
	}
	if got := session.Data(); !reflect.DeepEqual(got, before) {
		t.Fatalf("data changed after render: %#v vs %#v", got, before)
	}

	for _, locale := range []string{"en-US", "ja-JP", "zh-CN"} {
		presentation, err := session.SetLocale(locale)
		if err != nil {
			t.Fatalf("SetLocale(%s): %v", locale, err)
		}
		if presentation.Locale != i18n.NormalizeLocale(locale) {
			t.Errorf("locale = %q", presentation.Locale)
		}
		if presentation.Focus.Field != "email" || presentation.Focus.Selector != "#field-email" {
			t.Errorf("%s focus drifted to %+v", locale, presentation.Focus)
		}
		if len(presentation.Order) != 2 || presentation.Order[0] != "email" || presentation.Order[1] != "name" {
			t.Errorf("%s field order = %v", locale, presentation.Order)
		}
		after := session.Data()
		if !reflect.DeepEqual(after, data) {
			t.Fatalf("%s: form data changed by language update: %#v", locale, after)
		}
	}

	// Updating a form value mutates data only; error anchors stay identical.
	session.SetFieldValue("email", "still-bad@")
	if session.Data()["email"] != "still-bad@" {
		t.Errorf("SetFieldValue did not update data")
	}
	en, err := session.SetLocale("en-US")
	if err != nil {
		t.Fatal(err)
	}
	if en.Focus.Selector != "#field-email" {
		t.Errorf("focus changed after data edit: %s", en.Focus.Selector)
	}
	if session.Data()["name"] != "张三" || session.Data()["age"] != 17 {
		t.Errorf("unrelated form values changed: %#v", session.Data())
	}
}

// TestSessionDataDefensiveCopy verifies callers cannot alias session state.
func TestSessionDataDefensiveCopy(t *testing.T) {
	session := formerr.NewFormSession(formerr.NewPresenter(), "en-US", formerr.FormData{"email": "a@b.c"}, nil)
	data := session.Data()
	data["email"] = "mutated"
	data["extra"] = true
	if session.Data()["email"] != "a@b.c" {
		t.Fatal("session data aliased returned map")
	}
	if _, ok := session.Data()["extra"]; ok {
		t.Fatal("returned map mutation leaked into session")
	}
}
