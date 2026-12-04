package api

import (
	"encoding/json"
	"net/http"

	"localnumber/internal/number"
	"localnumber/internal/task"
)

// Service holds the shared task manager used by all handlers.
type Service struct {
	Manager *task.Manager
}

// NewService wires a fresh manager.
func NewService() *Service {
	return &Service{Manager: task.NewManager()}
}

// Routes registers the versioned local API on the given mux.
func (s *Service) Routes(mux *http.ServeMux) {
	mux.HandleFunc("/api/v1/parse", s.handleParseV1)
	mux.HandleFunc("/api/v2/parse", s.handleParseV2)
	mux.HandleFunc("/api/v2/tasks", s.handleCreateTask)
	mux.HandleFunc("/api/v2/tasks/", s.handleTask)
	mux.HandleFunc("/api/locales", s.handleLocales)
}

type parseRequest struct {
	Input  string `json:"input"`
	Locale string `json:"locale"`
}

// apiError is the single error envelope across versions.
type apiError struct {
	OK      bool   `json:"ok"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeParseError(w http.ResponseWriter, pe *number.ParseError, status int) {
	writeJSON(w, status, apiError{
		OK:      false,
		Code:    string(pe.Code),
		Message: pe.Detail,
	})
}

func decodeBody(w http.ResponseWriter, r *http.Request) (parseRequest, bool) {
	defer r.Body.Close()
	var req parseRequest
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, apiError{
			OK: false, Code: "METHOD_NOT_ALLOWED", Message: "use POST",
		})
		return req, false
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, apiError{
			OK: false, Code: "BAD_REQUEST", Message: "invalid JSON body: " + err.Error(),
		})
		return req, false
	}
	if req.Locale == "" {
		writeJSON(w, http.StatusBadRequest, apiError{
			OK: false, Code: "BAD_REQUEST", Message: "locale is required",
		})
		return req, false
	}
	return req, true
}

func (s *Service) handleLocales(w http.ResponseWriter, r *http.Request) {
	type localeInfo struct {
		ID         string `json:"id"`
		GroupSep   string `json:"group_separator"`
		DecimalSep string `json:"decimal_separator"`
		Primary    int    `json:"primary_group_size"`
		Secondary  int    `json:"secondary_group_size"`
	}
	infos := make([]localeInfo, 0)
	for _, id := range number.LocaleIDs() {
		locale, _ := number.Lookup(id)
		infos = append(infos, localeInfo{
			ID:         locale.ID,
			GroupSep:   locale.FormatGroupSep(),
			DecimalSep: locale.DecimalSep,
			Primary:    locale.Group.Primary,
			Secondary:  locale.Group.Secondary,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"locales": infos})
}
