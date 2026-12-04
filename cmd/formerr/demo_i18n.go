package main

import (
	"reflect"
	"strings"

	"formerr/internal/formerr"
	"formerr/internal/i18n"
	"formerr/internal/render"
)

// 1. Same error in three languages: identical field and focus.
func demoThreeLocales(c *demoChecker) {
	c.section("1. 同一错误在 zh-CN / en-US / ja-JP 下字段与焦点一致")
	presenter := formerr.NewPresenter()
	record := formerr.ErrorRecord{
		ID: "err-email", Field: "email", Code: "validation.email", Severity: formerr.SeverityError,
	}
	anchors := map[string]string{}
	messages := map[string]string{}
	for _, locale := range i18n.SupportedLocales {
		presentation, err := presenter.Render(locale, []formerr.ErrorRecord{record})
		if err != nil {
			c.check(false, locale+" render", err.Error())
			continue
		}
		field := presentation.Fields[0]
		anchors[locale] = field.Focus
		messages[locale] = field.Message
		c.check(field.Field == "email" && field.ElementID == "field-email",
			locale+" field anchor", field.Field, field.ElementID)
		c.check(presentation.Focus != nil && presentation.Focus.Selector == "#field-email",
			locale+" focus selector", presentation.Focus.Selector)
	}
	c.check(anchors["zh-CN"] == "#field-email" && anchors["en-US"] == "#field-email" && anchors["ja-JP"] == "#field-email",
		"three locales share one focus target", anchors)
	c.check(messages["zh-CN"] != messages["en-US"] && messages["en-US"] != messages["ja-JP"],
		"localized messages differ", messages)
}

// 2. Unknown code: diagnosable fallback with field/language/raw params.
func demoUnknownCode(c *demoChecker) {
	c.section("2. 未知错误代码显示可诊断回退（字段/语言/原始参数）")
	presenter := formerr.NewPresenter()
	record := formerr.ErrorRecord{
		ID: "err-unknown", Field: "phone", Code: "billing.unknown_phase",
		Params: i18n.Params{"invoice": "INV-2026-0001", "amount": 42.5}, Severity: formerr.SeverityError,
	}
	for _, locale := range i18n.SupportedLocales {
		presentation, err := presenter.Render(locale, []formerr.ErrorRecord{record})
		if err != nil {
			c.check(false, locale+" render", err.Error())
			continue
		}
		message := presentation.Fields[0].Message
		c.check(strings.Contains(message, "billing.unknown_phase"), locale+" fallback keeps code", message)
		c.check(strings.Contains(message, "phone") && strings.Contains(message, locale),
			locale+" fallback keeps field and language", message)
		c.check(strings.Contains(message, "INV-2026-0001") && strings.Contains(message, "42.5"),
			locale+" fallback keeps raw params", message)
		c.check(len(presentation.Diagnostics) == 1 && presentation.Diagnostics[0].Reason == "unknown_error_code",
			locale+" structured diagnostic", presentation.Diagnostics)
	}
}

// 3. Language switch keeps the same field and never changes form data.
func demoLanguageSwitchData(c *demoChecker) {
	c.section("3. 切换语言后同一错误定位同一字段，表单数据不变")
	presenter := formerr.NewPresenter()
	data := formerr.FormData{"email": "bad@", "name": "李四", "age": 20}
	records := []formerr.ErrorRecord{
		{ID: "e1", Field: "email", Code: "validation.email", Severity: formerr.SeverityError},
		{ID: "e2", Field: "name", Code: "validation.required", Severity: formerr.SeverityWarning},
	}
	session := formerr.NewFormSession(presenter, "zh-CN", data, records)
	original := session.Data()
	focusByLocale := map[string]string{}
	for _, locale := range []string{"zh-CN", "en-US", "ja-JP", "zh-CN"} {
		presentation, err := session.SetLocale(locale)
		if err != nil {
			c.check(false, "switch to "+locale, err.Error())
			continue
		}
		focusByLocale[locale] = presentation.Focus.Selector
		c.check(reflect.DeepEqual(session.Data(), original),
			"data unchanged after "+locale, session.Data())
	}
	c.check(focusByLocale["zh-CN"] == "#field-email" && focusByLocale["en-US"] == "#field-email" &&
		focusByLocale["ja-JP"] == "#field-email", "focus stable across switches", focusByLocale)
}

// 4. Multiple errors on one field merge by severity then first occurrence.
func demoMerge(c *demoChecker) {
	c.section("4. 同字段多错误按严重度与首次出现顺序合并")
	records := []formerr.ErrorRecord{
		{ID: "first-warning", Field: "email", Code: "validation.min_length", Severity: formerr.SeverityWarning},
		{ID: "later-critical", Field: "email", Code: "validation.pattern", Severity: formerr.SeverityCritical},
		{ID: "other-error", Field: "name", Code: "validation.required", Severity: formerr.SeverityError},
		{ID: "tie-earliest", Field: "name", Code: "validation.pattern", Severity: formerr.SeverityError},
	}
	groups := formerr.MergeByField(records)
	c.check(len(groups) == 2, "two field groups in first-occurrence order", len(groups))
	c.check(groups[0].Field == "email" && groups[0].Primary.ID == "later-critical",
		"email primary = highest severity", groups[0].Primary.ID)
	c.check(groups[1].Field == "name" && groups[1].Primary.ID == "other-error",
		"name tie keeps earliest occurrence", groups[1].Primary.ID)
	focus := formerr.SelectFocusGroup(groups)
	c.check(focus != nil && focus.Field == "email" && focus.Primary.ID == "later-critical",
		"global focus on critical email error", focus.Field, focus.Primary.ID)

	presentation, err := formerr.NewPresenter().Render("zh-CN", records)
	if err != nil {
		c.check(false, "merged render", err.Error())
		return
	}
	emailView := presentation.FieldViewByKey("email")
	c.check(emailView != nil && emailView.Count == 2 && emailView.PrimaryCode == "validation.pattern",
		"merged field view keeps all errors with severity winner", emailView.Count, emailView.PrimaryCode)
}

// 8. HTML rendering carries identical anchors in all languages.
func demoHTML(c *demoChecker) {
	c.section("8. HTML 呈现：三种语言锚点与 autofocus 一致")
	presenter := formerr.NewPresenter()
	records := []formerr.ErrorRecord{{ID: "e1", Field: "email", Code: "validation.email", Severity: formerr.SeverityError}}
	data := formerr.FormData{"email": "demo@example"}
	for _, locale := range i18n.SupportedLocales {
		presentation, err := presenter.Render(locale, records)
		if err != nil {
			c.check(false, locale+" html render", err.Error())
			continue
		}
		page, err := render.RenderHTML(presentation, data)
		if err != nil {
			c.check(false, locale+" html template", err.Error())
			continue
		}
		c.check(strings.Contains(page, `data-field="email"`) && strings.Contains(page, `autofocus data-autofocus="true"`),
			locale+" html anchors/focus")
		c.check(strings.Contains(page, `value="demo@example"`), locale+" html echoes data")
	}
}
