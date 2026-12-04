package formerr

import "formerr/internal/i18n"

// RenderFieldView renders exactly one merged field region. It is the unit of
// recomputation used by IncrementalPresenter.
func (p *Presenter) RenderFieldView(catalog *i18n.Catalog, locale string, group FieldGroup) FieldView {
	fieldView := FieldView{
		Field:     group.Field,
		Label:     p.fieldLabel(catalog, group.Field),
		ElementID: p.registry.ElementID(group.Field),
		Focus:     p.registry.FocusSelector(group.Field),
		Errors:    make([]ViewError, 0, len(group.Records)),
		HasError:  true,
	}

	for index, record := range group.Records {
		viewError := p.renderViewError(catalog, locale, record, index)
		fieldView.Errors = append(fieldView.Errors, viewError)
	}

	primaryIndex := group.PrimaryIndex
	if primaryIndex < 0 || primaryIndex >= len(fieldView.Errors) {
		primaryIndex = 0
	}
	primaryView := fieldView.Errors[primaryIndex]
	fieldView.PrimaryID = group.Primary.ID
	fieldView.PrimaryCode = group.Primary.Code
	fieldView.Severity = NormalizeSeverity(group.Primary.Severity)
	fieldView.Message = primaryView.Message
	fieldView.Count = len(fieldView.Errors)
	return fieldView
}

// RenderSummary builds the form-level summary region.
func (p *Presenter) RenderSummary(catalog *i18n.Catalog, records []ErrorRecord) Summary {
	totalErrors := len(records)
	criticalCount := 0
	unknownCount := 0
	for _, record := range records {
		if NormalizeSeverity(record.Severity) == SeverityCritical {
			criticalCount++
		}
		if _, ok := catalog.Lookup(record.Code); !ok {
			unknownCount++
		}
	}
	message, _, _ := catalog.Render(i18n.Code("summary.errors"), i18n.Params{"count": totalErrors})
	return Summary{
		TotalErrors:   totalErrors,
		FieldCount:    len(MergeByField(records)),
		CriticalCount: criticalCount,
		UnknownCount:  unknownCount,
		Message:       message,
	}
}

// RenderFocus builds the global focus region from merged groups.
func (p *Presenter) RenderFocus(catalog *i18n.Catalog, groups []FieldGroup) *FocusInfo {
	focusGroup := SelectFocusGroup(groups)
	if focusGroup == nil {
		return nil
	}
	focusField := focusGroup.Field
	hintParams := i18n.Params{"field": p.fieldLabel(catalog, focusField)}
	hint, _, _ := catalog.Render(i18n.Code("focus.first_field"), hintParams)
	return &FocusInfo{
		Field:     focusField,
		Selector:  p.registry.FocusSelector(focusField),
		ElementID: p.registry.ElementID(focusField),
		Message:   hint,
	}
}
