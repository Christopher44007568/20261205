package formerr

import "formerr/internal/i18n"

// FormSession keeps the user's form data and the language-independent error
// records together with a presenter. Switching language only re-renders
// messages; the form data and error identity are never rewritten.
type FormSession struct {
	presenter *Presenter
	locale    string
	data      FormData
	records   []ErrorRecord
}

// NewFormSession creates a session. The data and records are retained by the
// session; callers should treat the session as the owner of the working copy.
func NewFormSession(presenter *Presenter, locale string, data FormData, records []ErrorRecord) *FormSession {
	return &FormSession{
		presenter: presenter,
		locale:    i18n.NormalizeLocale(locale),
		data:      data.Clone(),
		records:   append([]ErrorRecord(nil), records...),
	}
}

// Locale returns the canonical current locale.
func (s *FormSession) Locale() string { return s.locale }

// SetLocale changes the display language and immediately re-renders. Form
// data is untouched.
func (s *FormSession) SetLocale(locale string) (*Presentation, error) {
	s.locale = i18n.NormalizeLocale(locale)
	return s.Present()
}

// Present renders the current records in the current locale.
func (s *FormSession) Present() (*Presentation, error) {
	return s.presenter.Render(s.locale, s.records)
}

// SetFieldValue updates one form value. Only form data changes; error records
// and their field anchors remain stable.
func (s *FormSession) SetFieldValue(field string, value any) {
	if s.data == nil {
		s.data = FormData{}
	}
	s.data[field] = value
}

// Data returns a defensive copy of the form data.
func (s *FormSession) Data() FormData { return s.data.Clone() }

// ReplaceData replaces all form values.
func (s *FormSession) ReplaceData(data FormData) { s.data = data.Clone() }

// SetRecords replaces the language-independent error records.
func (s *FormSession) SetRecords(records []ErrorRecord) {
	s.records = append([]ErrorRecord(nil), records...)
}

// Records returns a copy of the current error records.
func (s *FormSession) Records() []ErrorRecord { return append([]ErrorRecord(nil), s.records...) }
