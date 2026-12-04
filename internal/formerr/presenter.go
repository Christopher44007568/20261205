package formerr

import (
	"fmt"

	"formerr/internal/i18n"
)

// Option configures a Presenter.
type Option func(*Presenter)

// WithCatalogProvider overrides the catalog source (used by tests and by the
// candidate/version resolver wiring).
func WithCatalogProvider(provider i18n.CatalogProvider) Option {
	return func(p *Presenter) { p.catalogs = provider }
}

// WithFieldRegistry replaces the field anchor registry.
func WithFieldRegistry(registry *FieldRegistry) Option {
	return func(p *Presenter) { p.registry = registry }
}

// Presenter turns language-independent ErrorRecords into locale-specific
// Presentations. It never mutates records or form data.
type Presenter struct {
	catalogs i18n.CatalogProvider
	fallback *i18n.EmbeddedCatalogs
	registry *FieldRegistry
}

// NewPresenter creates a presenter backed by the bundled zh-CN/en-US/ja-JP
// catalogs.
func NewPresenter(options ...Option) *Presenter {
	embedded := i18n.MustEmbedded()
	presenter := &Presenter{
		catalogs: embedded,
		fallback: embedded,
		registry: NewFieldRegistry(),
	}
	for _, option := range options {
		option(presenter)
	}
	if presenter.registry == nil {
		presenter.registry = NewFieldRegistry()
	}
	if presenter.catalogs == nil {
		presenter.catalogs = embedded
	}
	return presenter
}

// Registry exposes the field anchor registry.
func (p *Presenter) Registry() *FieldRegistry { return p.registry }

// Catalog resolves the catalog for a normalized locale, degrading to the
// bundled default if the configured provider fails.
func (p *Presenter) Catalog(locale string) (*i18n.Catalog, string, error) {
	canonical := i18n.NormalizeLocale(locale)
	catalog, err := p.catalogs.Catalog(canonical)
	if err == nil && catalog != nil {
		return catalog, canonical, nil
	}
	if p.fallback != nil {
		fallbackCatalog, fallbackErr := p.fallback.Catalog(canonical)
		if fallbackErr == nil {
			return fallbackCatalog, canonical, nil
		}
	}
	return nil, canonical, fmt.Errorf("formerr: no catalog for locale %q: %w", canonical, err)
}

// Render produces the presentation for the given locale and records. Record
// order is the first-occurrence order. Form data is not an argument because
// presentation must be independent of form values.
func (p *Presenter) Render(locale string, records []ErrorRecord) (*Presentation, error) {
	catalog, canonical, err := p.Catalog(locale)
	if err != nil {
		return nil, err
	}
	catalogVersion := catalog.SchemaVersion

	groups := MergeByField(records)
	presentation := &Presentation{
		Locale:         canonical,
		CatalogVersion: catalogVersion,
		Fields:         make([]FieldView, 0, len(groups)),
		Order:          make([]FieldKey, 0, len(groups)),
		Diagnostics:    make([]Diagnostic, 0),
		Summary:        p.RenderSummary(catalog, records),
		Focus:          p.RenderFocus(catalog, groups),
	}

	for _, group := range groups {
		presentation.Order = append(presentation.Order, group.Field)
		fieldView := p.RenderFieldView(catalog, canonical, group)
		for _, viewError := range fieldView.Errors {
			if viewError.Unknown && viewError.Diagnostic != nil {
				presentation.Diagnostics = append(presentation.Diagnostics, *viewError.Diagnostic)
			}
		}
		presentation.Fields = append(presentation.Fields, fieldView)
	}
	return presentation, nil
}

func (p *Presenter) fieldLabel(catalog *i18n.Catalog, field FieldKey) string {
	spec := p.registry.Spec(field)
	labelCode := spec.LabelCode
	if labelCode == "" {
		labelCode = i18n.Code("field." + string(field))
	}
	if label, ok := catalog.Lookup(labelCode); ok && label != "" {
		message, _ := i18n.Interpolate(label, nil)
		return message
	}
	return string(field)
}

func (p *Presenter) renderViewError(catalog *i18n.Catalog, locale string, record ErrorRecord, order int) ViewError {
	severity := NormalizeSeverity(record.Severity)
	view := ViewError{
		ID:       record.ID,
		Field:    record.Field,
		Code:     record.Code,
		Params:   record.Params,
		Severity: severity,
		Focus:    p.registry.FocusSelector(record.Field),
		Order:    order,
	}

	message, ok, missing := catalog.Render(record.Code, record.Params)
	if ok {
		view.Message = message
		view.Missing = missing
		return view
	}

	// Unknown code: never empty or panicked. Emit a diagnosable fallback that
	// carries field, language and the raw parameters, plus a structured
	// Diagnostic for machine consumers.
	view.Unknown = true
	view.Diagnostic = &Diagnostic{
		Field:  record.Field,
		Locale: locale,
		Code:   record.Code,
		Params: record.Params,
		Reason: "unknown_error_code",
	}
	fallbackParams := i18n.Params{
		"code":   string(record.Code),
		"field":  string(record.Field),
		"locale": locale,
		"params": i18n.ParamsJSON(record.Params),
	}
	if fallback, found, _ := catalog.Render(i18n.Code("diagnostic.unknown_code"), fallbackParams); found && fallback != "" {
		view.Message = fallback
		return view
	}
	view.Message = fmt.Sprintf(
		"unknown error code %q (field: %s; language: %s; raw params: %s)",
		record.Code, record.Field, locale, i18n.ParamsJSON(record.Params),
	)
	return view
}
