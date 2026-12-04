// Package httpserver exposes the multilingual form error presenter as a local
// read-only demo service: an HTML form with language switching and JSON APIs
// for presentations and incremental source deletion.
package httpserver

import (
	"encoding/json"
	"net/http"

	"formerr/internal/formerr"
	"formerr/internal/i18n"
	"formerr/internal/render"
)

// Server holds the seeded demo form, data and incremental presenter.
type Server struct {
	presenter *formerr.Presenter
	inc       *formerr.IncrementalPresenter
	data      formerr.FormData
	sources   []formerr.Source
	records   []formerr.ErrorRecord
}

// NewDemoServer seeds a form with merged field errors, localized messages,
// an unknown code with diagnostic fallback and two contributing sources.
func NewDemoServer() *Server {
	presenter := formerr.NewPresenter()
	sources := []formerr.Source{
		{ID: "src-validation", Name: "validation rules"},
		{ID: "src-profile", Name: "profile service"},
	}
	records := []formerr.ErrorRecord{
		{ID: "e-email-format", Field: "email", Code: "validation.email", Severity: formerr.SeverityError, SourceID: "src-validation"},
		{ID: "e-email-length", Field: "email", Code: "validation.min_length", Params: i18n.Params{"min": 6, "actual": 2}, Severity: formerr.SeverityWarning, SourceID: "src-validation"},
		{ID: "e-name-required", Field: "name", Code: "validation.required", Severity: formerr.SeverityError, SourceID: "src-validation"},
		{ID: "e-age-range", Field: "age", Code: "validation.range", Params: i18n.Params{"min": 18, "max": 99}, Severity: formerr.SeverityWarning, SourceID: "src-profile"},
		{ID: "e-phone-unknown", Field: "phone", Code: "unknown.code.phone_format", Params: i18n.Params{"country": "CN", "digits": 11}, Severity: formerr.SeverityError, SourceID: "src-profile"},
	}
	data := formerr.FormData{
		"email": "not-an-email",
		"name":  "",
		"age":   17,
		"phone": "138",
	}
	inc := formerr.NewIncrementalPresenter(presenter, "zh-CN")
	if _, err := inc.Sync("zh-CN", sources, records); err != nil {
		panic(err)
	}
	return &Server{
		presenter: presenter,
		inc:       inc,
		data:      data,
		sources:   sources,
		records:   records,
	}
}

// Incremental exposes the incremental presenter for inspection/tests.
func (s *Server) Incremental() *formerr.IncrementalPresenter { return s.inc }

// Handler builds the HTTP mux.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /", s.handleIndex)
	mux.HandleFunc("GET /api/presentation", s.handlePresentation)
	mux.HandleFunc("DELETE /api/sources/{id}", s.handleDeleteSource)
	return logRequests(mux)
}

func (s *Server) handleHealth(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]string{"status": "ok", "feature": "multilingual-form-error-presenter"})
}

func (s *Server) handleIndex(writer http.ResponseWriter, request *http.Request) {
	locale := request.URL.Query().Get("lang")
	if locale == "" {
		locale = s.inc.Locale()
	}
	delta, err := s.inc.SetLocale(locale)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	page, err := render.RenderHTML(delta.Presentation, s.data)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write([]byte(page))
}

func (s *Server) handlePresentation(writer http.ResponseWriter, request *http.Request) {
	locale := request.URL.Query().Get("lang")
	var presentation *formerr.Presentation
	if locale != "" {
		delta, err := s.inc.SetLocale(locale)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		presentation = delta.Presentation
	} else {
		var err error
		presentation, err = s.inc.Presentation()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	}
	writeJSON(writer, http.StatusOK, presentation)
}

func (s *Server) handleDeleteSource(writer http.ResponseWriter, request *http.Request) {
	sourceID := request.PathValue("id")
	if sourceID == "" {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "missing source id"})
		return
	}
	delta, err := s.inc.DeleteSource(sourceID)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, delta)
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	encoder := json.NewEncoder(writer)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(value)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		next.ServeHTTP(writer, request)
	})
}
