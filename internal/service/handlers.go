package service

import (
	"encoding/json"
	"net/http"
	"sort"
	"time"

	"multilang-filename/internal/filename"
)

// Server bundles the store and HTTP routes.
type Server struct {
	store *Store
	mux   *http.ServeMux
	now   func() time.Time
}

// NewServer wires all /api routes and serves web/ as static content.
func NewServer(store *Store) *Server {
	server := &Server{store: store, now: time.Now}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/scenarios", server.handleScenarios)
	mux.HandleFunc("POST /api/scenarios/active", server.handleActiveScenario)
	mux.HandleFunc("GET /api/documents", server.handleDocuments)
	mux.HandleFunc("GET /api/records", server.handleRecords)
	mux.HandleFunc("POST /api/filenames/preview", server.handlePreview)
	mux.HandleFunc("POST /api/downloads", server.handleDownload)
	mux.HandleFunc("GET /api/sync-stats", server.handleSyncStats)
	mux.HandleFunc("GET /api/reference-data", server.handleReferenceData)
	server.mux = mux
	return server
}

// Handler exposes the routed mux, including static file mounting done by main.
func (s *Server) Handler() http.Handler { return s.mux }

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"code": code, "message": message})
}

func (s *Server) handleScenarios(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"scenarios": s.store.ListScenarios(),
		"active":    s.store.ActiveScenario(),
	})
}

type activeScenarioRequest struct {
	ScenarioID string `json:"scenarioId"`
}

func (s *Server) handleActiveScenario(w http.ResponseWriter, r *http.Request) {
	var req activeScenarioRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body must be JSON")
		return
	}
	if !s.store.SetActiveScenario(req.ScenarioID) {
		writeError(w, http.StatusNotFound, "unknown_scenario", "scenario does not exist")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"active": req.ScenarioID})
}

// DocumentView is the page-facing document with the sync invariant explicit.
type DocumentView struct {
	Document
	CanSync bool `json:"canSync"`
}

func filterDocuments(docs []Document, status, synced string) []Document {
	out := make([]Document, 0, len(docs))
	for _, doc := range docs {
		if status != "" && string(doc.Status) != status {
			continue
		}
		if synced == "true" && !doc.Synced {
			continue
		}
		if synced == "false" && doc.Synced {
			continue
		}
		out = append(out, doc)
	}
	return out
}

func (s *Server) handleDocuments(w http.ResponseWriter, r *http.Request) {
	scenarioID := r.URL.Query().Get("scenarioId")
	if scenarioID == "" {
		scenarioID = s.store.ActiveScenario()
	}
	docs := s.store.Documents(scenarioID)
	if docs == nil {
		writeError(w, http.StatusNotFound, "unknown_scenario", "scenario does not exist")
		return
	}
	// Filtering only narrows what the page displays; no document is mutated.
	docs = filterDocuments(docs, r.URL.Query().Get("status"), r.URL.Query().Get("synced"))
	views := make([]DocumentView, 0, len(docs))
	for _, doc := range docs {
		views = append(views, DocumentView{Document: doc, CanSync: doc.CanSync()})
	}
	writeJSON(w, http.StatusOK, map[string]any{"scenarioId": scenarioID, "documents": views})
}

func (s *Server) handleRecords(w http.ResponseWriter, r *http.Request) {
	scenarioID := r.URL.Query().Get("scenarioId")
	if scenarioID == "" {
		scenarioID = s.store.ActiveScenario()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"scenarioId": scenarioID,
		"records":    s.store.Records(scenarioID),
	})
}

func (s *Server) today() string {
	return s.now().Format("20060102")
}

// PreviewRequest allows overriding language/type to preview a name without
// touching the stored document or any previously downloaded record.
type PreviewRequest struct {
	ScenarioID   string `json:"scenarioId"`
	DocumentID   string `json:"documentId"`
	LanguageCode string `json:"languageCode"`
	DocTypeID    string `json:"docTypeId"`
	Platform     string `json:"platform"`
	Date         string `json:"date"`
}

func (s *Server) buildInput(doc Document, req PreviewRequest, seq int) filename.Input {
	language := doc.LanguageCode
	if req.LanguageCode != "" {
		language = req.LanguageCode
	}
	docType := doc.DocTypeID
	if req.DocTypeID != "" {
		docType = req.DocTypeID
	}
	date := req.Date
	if date == "" {
		date = s.today()
	}
	return filename.Input{
		Title:        doc.Title,
		LanguageCode: language,
		DocTypeID:    docType,
		Version:      doc.Version,
		Date:         date,
		Sequence:     seq,
		Platform:     filename.Platform(req.Platform),
	}
}

func (s *Server) resolveScenarioDoc(req PreviewRequest) (string, Document, bool) {
	scenarioID := req.ScenarioID
	if scenarioID == "" {
		scenarioID = s.store.ActiveScenario()
	}
	doc, ok := s.store.Document(scenarioID, req.DocumentID)
	return scenarioID, doc, ok
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	var req PreviewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body must be JSON")
		return
	}
	scenarioID, doc, ok := s.resolveScenarioDoc(req)
	if !ok {
		writeError(w, http.StatusNotFound, "document_not_found", "scenario or document does not exist")
		return
	}
	seq := s.store.NextSequence(scenarioID, doc.ID, doc.Version, valueOrDate(req.Date, s.today()))
	result := filename.Build(s.buildInput(doc, req, seq))

	response := map[string]any{
		"scenarioId":       scenarioID,
		"documentId":       doc.ID,
		"sequence":         seq,
		"date":             valueOrDate(req.Date, s.today()),
		"plannedFileName":  result.FileName,
		"baseName":         result.BaseName,
		"ext":              result.Ext,
		"warnings":         result.Warnings,
		"rule":             result.Rule,
		"nameAlreadyTaken": false,
	}
	if recordID, taken := s.store.FileNameTaken(scenarioID, result.FileName); taken {
		response["nameAlreadyTaken"] = true
		response["conflict"] = s.buildConflict(scenarioID, s.buildInput(doc, req, seq), result, recordID)
	}
	writeJSON(w, http.StatusOK, response)
}

func valueOrDate(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func (s *Server) buildConflict(scenarioID string, in filename.Input, preferred filename.Result, existingID string) Conflict {
	candidates := make([]string, 0, 3)
	for number := 1; number <= 3; number++ {
		candidate := filename.Candidate(in, number)
		if _, taken := s.store.FileNameTaken(scenarioID, candidate.FileName); taken {
			continue
		}
		candidates = append(candidates, candidate.FileName)
	}
	return Conflict{
		ConflictingFileName: preferred.FileName,
		ExistingRecordID:    existingID,
		Candidates:          candidates,
	}
}

// DownloadRequest commits one immutable download record.
type DownloadRequest struct {
	PreviewRequest
	// FileName must equal a planned name; when a conflict is reported the page
	// resubmits with one of the offered candidate names.
	FileName string `json:"fileName"`
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	var req DownloadRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body must be JSON")
		return
	}
	scenarioID, doc, ok := s.resolveScenarioDoc(req.PreviewRequest)
	if !ok {
		writeError(w, http.StatusNotFound, "document_not_found", "scenario or document does not exist")
		return
	}
	date := valueOrDate(req.Date, s.today())
	seq := s.store.NextSequence(scenarioID, doc.ID, doc.Version, date)
	in := s.buildInput(doc, req.PreviewRequest, seq)
	planned := filename.Build(in)

	chosen := req.FileName
	if chosen == "" {
		chosen = planned.FileName
	}
	if existingID, taken := s.store.FileNameTaken(scenarioID, chosen); taken {
		writeJSON(w, http.StatusConflict, map[string]any{
			"code":     "file_name_conflict",
			"message":  "file name already exists; choose an alternative candidate",
			"conflict": s.buildConflict(scenarioID, in, planned, existingID),
		})
		return
	}
	if !isAcceptedName(chosen, planned, in) {
		writeError(w, http.StatusBadRequest, "unplanned_file_name",
			"fileName must match the planned name or one of its alternative candidates")
		return
	}

	record := Record{
		DocumentID:   doc.ID,
		Title:        doc.Title,
		LanguageCode: in.LanguageCode,
		DocTypeID:    in.DocTypeID,
		Version:      doc.Version,
		Date:         date,
		Platform:     string(in.Platform),
		FileName:     chosen,
		BaseName:     planned.BaseName,
		Ext:          planned.Ext,
		Warnings:     planned.Warnings,
	}
	saved, err := s.store.AppendRecord(scenarioID, record)
	if conflict, ok := err.(*ConflictError); ok {
		writeJSON(w, http.StatusConflict, map[string]any{
			"code":     "file_name_conflict",
			"message":  "file name already exists; choose an alternative candidate",
			"conflict": s.buildConflict(scenarioID, in, planned, conflict.ExistingRecordID),
		})
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "store_error", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"record": saved})
}

// isAcceptedName ensures the client can only commit the planned name or one of
// the deterministic alternative candidates generated for the same metadata.
func isAcceptedName(chosen string, planned filename.Result, in filename.Input) bool {
	if chosen == planned.FileName {
		return true
	}
	for number := 1; number <= 3; number++ {
		if filename.Candidate(in, number).FileName == chosen {
			return true
		}
	}
	return false
}

func (s *Server) handleSyncStats(w http.ResponseWriter, r *http.Request) {
	scenarioID := r.URL.Query().Get("scenarioId")
	if scenarioID == "" {
		scenarioID = s.store.ActiveScenario()
	}
	docs := s.store.Documents(scenarioID)
	if docs == nil {
		writeError(w, http.StatusNotFound, "unknown_scenario", "scenario does not exist")
		return
	}
	stats := SyncStats{Total: len(docs)}
	for _, doc := range docs {
		if doc.Status == StatusPendingDraft {
			stats.PendingDraft++
		}
		// The double condition makes the invariant explicit: a draft can never
		// be counted as synced even if a stale Synced flag says otherwise.
		if doc.Synced && doc.CanSync() {
			stats.Synced++
		}
		if doc.Status == StatusPendingDraft && doc.Synced {
			stats.DraftsIncludedInSynced++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"scenarioId": scenarioID, "stats": stats})
}

// ReferenceTypes exposes the shared language and type catalogs to the page.
func (s *Server) handleReferenceData(w http.ResponseWriter, _ *http.Request) {
	langs := make([]filename.Language, 0, len(filename.KnownLanguages))
	for _, lang := range filename.KnownLanguages {
		langs = append(langs, lang)
	}
	sort.Slice(langs, func(i, j int) bool { return langs[i].Code < langs[j].Code })
	types := make([]filename.DocType, 0, len(filename.KnownDocTypes))
	for _, docType := range filename.KnownDocTypes {
		types = append(types, docType)
	}
	sort.Slice(types, func(i, j int) bool { return types[i].ID < types[j].ID })
	writeJSON(w, http.StatusOK, map[string]any{"languages": langs, "docTypes": types})
}
