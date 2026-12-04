// Package render turns a formerr.Presentation into a locale-aware HTML form
// with stable field ids, data-field anchors and a deterministic autofocus
// target.
package render

import (
	"bytes"
	"embed"
	"encoding/json"
	"html/template"

	"formerr/internal/formerr"
	"formerr/internal/i18n"
)

//go:embed templates/form.html
var templateFS embed.FS

var formTemplate = template.Must(template.ParseFS(templateFS, "templates/form.html"))

// PageData is the template model.
type PageData struct {
	Presentation    *formerr.Presentation
	Data            formerr.FormData
	Locales         []string
	FocusField      formerr.FieldKey
	DiagnosticsJSON string
}

// FieldValue echoes the current form value for a field. Form data is read only
// here; rendering never modifies it.
func (d PageData) FieldValue(field formerr.FieldKey) string {
	if d.Data == nil {
		return ""
	}
	return i18n.FormatValue(d.Data[string(field)])
}

// RenderHTML renders the standard bundled-locale form page.
func RenderHTML(presentation *formerr.Presentation, data formerr.FormData) (string, error) {
	return RenderHTMLWithLocales(presentation, data, i18n.SupportedLocales)
}

// RenderHTMLWithLocales renders the form page with an explicit switcher list.
func RenderHTMLWithLocales(presentation *formerr.Presentation, data formerr.FormData, locales []string) (string, error) {
	diagnosticsJSON := ""
	if len(presentation.Diagnostics) > 0 {
		raw, err := json.MarshalIndent(presentation.Diagnostics, "", "  ")
		if err != nil {
			return "", err
		}
		diagnosticsJSON = string(raw)
	}
	pageData := PageData{
		Presentation:    presentation,
		Data:            data,
		Locales:         locales,
		DiagnosticsJSON: diagnosticsJSON,
	}
	if presentation.Focus != nil {
		pageData.FocusField = presentation.Focus.Field
	}
	var buffer bytes.Buffer
	if err := formTemplate.Execute(&buffer, pageData); err != nil {
		return "", err
	}
	return buffer.String(), nil
}
