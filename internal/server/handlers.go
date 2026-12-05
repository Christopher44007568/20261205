package server

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"pluralboundary/internal/plural"
)

func nowUTC() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

// APIError is the uniform error envelope carrying the schema version.
type APIError struct {
	SchemaVersion string `json:"schemaVersion"`
	Error         string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, APIError{SchemaVersion: APIVersion, Error: message})
}

// Handlers wires the store and language registry to HTTP routes.
type Handlers struct {
	Store     *Store
	Languages map[string]*plural.Language
}

// Routes returns the versioned mux. The API surface lives under /api/v1 so
// future incompatible versions can coexist.
func (h *Handlers) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/meta", h.handleMeta)
	mux.HandleFunc("GET /api/v1/empty", h.handleEmpty)
	mux.HandleFunc("GET /api/v1/languages", h.handleLanguages)
	mux.HandleFunc("GET /api/v1/matrix/{lang}", h.handleMatrix)
	mux.HandleFunc("GET /api/v1/matrix/{lang}/versions", h.handleVersions)
	mux.HandleFunc("GET /api/v1/matrix/{lang}/export", h.handleExport)
	mux.HandleFunc("POST /api/v1/matrix", h.handleCustomMatrix)
	mux.HandleFunc("POST /api/v1/refresh/{lang}", h.handleRefresh)
	mux.HandleFunc("POST /api/v1/diagnostics/{lang}/resolve", h.handleResolve)
	return mux
}

func (h *Handlers) handleMeta(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"schemaVersion": APIVersion,
		"categories":    plural.AllCategories,
		"groups": []string{
			plural.GroupZero, plural.GroupNegative, plural.GroupDecimal,
			plural.GroupLarge, plural.GroupInRange,
		},
		"diagnosticTypes": []string{plural.DiagMissingCategory, plural.DiagDuplicateRule},
		"serverTime":      nowUTC(),
	})
}

// handleEmpty returns the versioned empty-result sample that the Go sample
// interface uses to teach clients the shape of a zero-row response.
func (h *Handlers) handleEmpty(w http.ResponseWriter, r *http.Request) {
	lang := r.URL.Query().Get("language")
	if lang == "" {
		lang = "unconfigured"
	}
	empty := &VersionedMatrix{
		SchemaVersion: APIVersion,
		Language:      lang,
		Version:       0,
		GeneratedAt:   nowUTC(),
		Matrix: &plural.Matrix{
			Language:     lang,
			LanguageName: "empty sample",
			Defined:      []string{},
			Missing:      []string{},
			Rows:         []plural.CandidateResult{},
			Diagnostics:  []plural.Diagnostic{},
			GroupSummary: map[string]int{},
		},
		Resolutions: map[string]string{},
	}
	writeJSON(w, http.StatusOK, empty)
}

func (h *Handlers) handleLanguages(w http.ResponseWriter, _ *http.Request) {
	type langInfo struct {
		Tag        string   `json:"tag"`
		Name       string   `json:"name"`
		Type       string   `json:"type"`
		Categories []string `json:"categories"`
	}
	out := make([]langInfo, 0, len(h.Languages))
	for _, lang := range h.Languages {
		out = append(out, langInfo{
			Tag: lang.Tag, Name: lang.Name, Type: lang.Type,
			Categories: lang.Categories(),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"schemaVersion": APIVersion, "languages": out})
}

func (h *Handlers) resolveLanguage(w http.ResponseWriter, tag string) (*plural.Language, bool) {
	lang, ok := h.Languages[tag]
	if !ok {
		writeError(w, http.StatusNotFound, "unknown language: "+tag)
		return nil, false
	}
	return lang, true
}

func (h *Handlers) handleMatrix(w http.ResponseWriter, r *http.Request) {
	tag := r.PathValue("lang")
	if _, ok := h.resolveLanguage(w, tag); !ok {
		return
	}
	if raw := r.URL.Query().Get("version"); raw != "" {
		version, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid version: "+raw)
			return
		}
		vm, ok := h.Store.Version(tag, version)
		if !ok {
			writeError(w, http.StatusNotFound, "version not found: "+raw)
			return
		}
		h.attachResolved(vm)
		writeJSON(w, http.StatusOK, vm)
		return
	}
	vm, ok := h.Store.Latest(tag)
	if !ok {
		writeError(w, http.StatusNotFound, "no matrix for language: "+tag)
		return
	}
	h.attachResolved(vm)
	writeJSON(w, http.StatusOK, vm)
}

func (h *Handlers) attachResolved(vm *VersionedMatrix) {
	for i := range vm.Matrix.Diagnostics {
		d := &vm.Matrix.Diagnostics[i]
		d.Resolved = h.Store.IsResolved(vm.Language, d.ID)
	}
}

func (h *Handlers) handleVersions(w http.ResponseWriter, r *http.Request) {
	tag := r.PathValue("lang")
	if _, ok := h.resolveLanguage(w, tag); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"schemaVersion": APIVersion,
		"language":      tag,
		"versions":      h.Store.Versions(tag),
	})
}

func (h *Handlers) handleRefresh(w http.ResponseWriter, r *http.Request) {
	tag := r.PathValue("lang")
	lang, ok := h.resolveLanguage(w, tag)
	if !ok {
		return
	}
	vm := h.Store.Refresh(lang)
	h.attachResolved(vm)
	writeJSON(w, http.StatusCreated, vm)
}

type resolveRequest struct {
	DiagnosticID   string `json:"diagnosticId"`
	IdempotencyKey string `json:"idempotencyKey"`
}

func (h *Handlers) handleResolve(w http.ResponseWriter, r *http.Request) {
	tag := r.PathValue("lang")
	if _, ok := h.resolveLanguage(w, tag); !ok {
		return
	}
	var req resolveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	if req.DiagnosticID == "" {
		writeError(w, http.StatusBadRequest, "diagnosticId is required")
		return
	}
	applied, key := h.Store.Resolve(tag, req.DiagnosticID, req.IdempotencyKey)
	status := http.StatusCreated
	if !applied {
		status = http.StatusOK // retry of the same logical request, no duplicate effect
	}
	writeJSON(w, status, map[string]any{
		"schemaVersion":  APIVersion,
		"language":       tag,
		"diagnosticId":   req.DiagnosticID,
		"idempotencyKey": key,
		"applied":        applied,
		"duplicate":      !applied,
	})
}

type customMatrixRequest struct {
	Tag   string            `json:"tag"`
	Name  string            `json:"name"`
	Rules map[string]string `json:"rules"`
}

func (h *Handlers) handleCustomMatrix(w http.ResponseWriter, r *http.Request) {
	var req customMatrixRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	if req.Tag == "" {
		writeError(w, http.StatusBadRequest, "tag is required")
		return
	}
	lang, err := plural.CustomLanguage(req.Tag, req.Name, req.Rules)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid plural rules: "+err.Error())
		return
	}
	vm := h.Store.Refresh(lang)
	h.Languages[lang.Tag] = lang
	h.attachResolved(vm)
	writeJSON(w, http.StatusCreated, vm)
}

func (h *Handlers) handleExport(w http.ResponseWriter, r *http.Request) {
	tag := r.PathValue("lang")
	if _, ok := h.resolveLanguage(w, tag); !ok {
		return
	}
	vm, ok := h.Store.Latest(tag)
	if !ok {
		writeError(w, http.StatusNotFound, "no matrix for language: "+tag)
		return
	}
	h.attachResolved(vm)

	format := strings.ToLower(r.URL.Query().Get("format"))
	switch format {
	case "", "json":
		w.Header().Set("Content-Disposition",
			`attachment; filename="matrix-`+tag+`-v`+strconv.FormatInt(vm.Version, 10)+`.json"`)
		writeJSON(w, http.StatusOK, vm)
	case "csv":
		h.exportCSV(w, vm)
	default:
		writeError(w, http.StatusBadRequest, "unsupported format: "+format)
	}
}

func (h *Handlers) exportCSV(w http.ResponseWriter, vm *VersionedMatrix) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition",
		`attachment; filename="matrix-`+vm.Language+`-v`+strconv.FormatInt(vm.Version, 10)+`.csv"`)
	cw := csv.NewWriter(w)
	defer cw.Flush()
	_ = cw.Write([]string{
		"schemaVersion", "language", "matrixVersion", "candidateId", "group",
		"input", "effectiveCategory", "multiMatched", "fallbackOther",
		"hitCategory", "priority", "ruleSource", "diagnosticIds",
	})
	for _, row := range vm.Matrix.Rows {
		hits := ""
		priorities := ""
		sources := ""
		for i, hit := range row.Hits {
			if i > 0 {
				hits += "|"
				priorities += "|"
				sources += "|"
			}
			hits += hit.Category
			priorities += strconv.Itoa(hit.Priority)
			sources += hit.RuleSource
		}
		_ = cw.Write([]string{
			APIVersion, vm.Language, strconv.FormatInt(vm.Version, 10),
			row.Candidate.ID, row.Candidate.Group, row.Candidate.Input,
			row.Effective, strconv.FormatBool(row.MultiMatched),
			strconv.FormatBool(row.FallbackOther), hits, priorities, sources,
			strings.Join(row.DiagnosticIDs, "|"),
		})
	}
}
