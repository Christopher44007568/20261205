// Package server exposes the versioned audit API and serves the dashboard and
// local test pages over plain HTTP on localhost.
package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"zomaudit/internal/store"
)

// EngineVersion is bumped whenever the browser-side detection rules change,
// so stale combo results are never mistaken for current ones.
const EngineVersion = "engine-2026.12.0-1"

const apiPrefix = "/api/v1/"

// DefaultViewports are the required narrow viewport plus a desktop baseline.
var DefaultViewports = []store.ViewportSpec{
	{ID: "narrow", Label: "窄屏 375×800", Width: 375, Height: 800},
	{ID: "desktop", Label: "桌面 1280×900", Width: 1280, Height: 900},
}

// DefaultZooms are the audit zoom levels requested by the spec.
var DefaultZooms = []float64{1.25, 1.5, 2}

type Server struct {
	st      *store.Store
	pageDir string
	webFS   fs.FS
	mux     *http.ServeMux
}

func New(st *store.Store, pageDir string, webFS fs.FS) (*Server, error) {
	srv := &Server{st: st, pageDir: pageDir, webFS: webFS, mux: http.NewServeMux()}
	srv.routes()
	if err := srv.scanPages(); err != nil {
		return nil, err
	}
	return srv, nil
}

func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}))
	s.mux.HandleFunc("GET "+apiPrefix+"config", s.getConfig)
	s.mux.HandleFunc("GET "+apiPrefix+"pages", s.listPages)
	s.mux.HandleFunc("GET "+apiPrefix+"pages/{id}", s.getPage)
	s.mux.HandleFunc("PUT "+apiPrefix+"pages/{id}", s.updatePage)
	s.mux.HandleFunc("GET "+apiPrefix+"audits", s.getAudit)
	s.mux.HandleFunc("POST "+apiPrefix+"audits", s.postAudit)
	s.mux.HandleFunc("GET "+apiPrefix+"findings", s.listFindings)
	s.mux.HandleFunc("PUT "+apiPrefix+"findings/{id}", s.updateFinding)
	s.mux.HandleFunc("POST "+apiPrefix+"cleanup", s.cleanup)
	s.mux.HandleFunc("GET "+apiPrefix+"snapshot", s.snapshot)

	s.mux.Handle("GET /testpages/", http.StripPrefix("/testpages/", http.FileServer(http.Dir(s.pageDir))))
	s.mux.Handle("/", http.FileServer(http.FS(s.webFS)))
}

// scanPages registers every .html file in the test page directory and keeps
// the stored content version in sync with the file on disk.
func (s *Server) scanPages() error {
	entries, err := os.ReadDir(s.pageDir)
	if err != nil {
		return fmt.Errorf("scan test pages: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".html") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".html")
		path := filepath.Join(s.pageDir, entry.Name())
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		s.st.UpsertPage(id, titleFromHTML(id, content), "/testpages/"+entry.Name(), content)
	}
	return nil
}

func titleFromHTML(id string, content []byte) string {
	html := string(content)
	open := strings.Index(html, "<title>")
	if open < 0 {
		return id
	}
	rest := html[open+len("<title>"):]
	closeTag := strings.Index(rest, "</title>")
	if closeTag < 0 {
		return id
	}
	title := strings.TrimSpace(rest[:closeTag])
	if title == "" {
		return id
	}
	return title
}

func (s *Server) getConfig(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"engineVersion": EngineVersion,
		"viewports":     DefaultViewports,
		"zooms":         DefaultZooms,
	})
}

func (s *Server) listPages(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.st.ListPages())
}

type pageDetail struct {
	Record *store.PageRecord `json:"record"`
	HTML   string            `json:"html"`
}

func (s *Server) getPage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rec, err := s.st.GetPage(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	content, err := os.ReadFile(filepath.Join(s.pageDir, id+".html"))
	if err != nil {
		writeError(w, http.StatusNotFound, "page file missing")
		return
	}
	writeJSON(w, http.StatusOK, pageDetail{Record: rec, HTML: string(content)})
}

type updatePageRequest struct {
	HTML string `json:"html"`
}

func (s *Server) updatePage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !safePageID(id) {
		writeError(w, http.StatusBadRequest, "invalid page id")
		return
	}
	var req updatePageRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	path := filepath.Join(s.pageDir, id+".html")
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		writeError(w, http.StatusNotFound, "unknown page; only existing test pages can be edited")
		return
	}
	if err := os.WriteFile(path, []byte(req.HTML), 0o644); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	rec := s.st.UpsertPage(id, titleFromHTML(id, []byte(req.HTML)), "/testpages/"+id+".html", []byte(req.HTML))
	writeJSON(w, http.StatusOK, rec)
}

func safePageID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

type auditQuery struct {
	PageID        string  `json:"pageId"`
	PageVersion   string  `json:"pageVersion"`
	ViewportID    string  `json:"viewportId"`
	Zoom          float64 `json:"zoom"`
	EngineVersion string  `json:"engineVersion"`
}

func (s *Server) getAudit(w http.ResponseWriter, r *http.Request) {
	q := auditQuery{
		PageID:        r.URL.Query().Get("pageId"),
		PageVersion:   r.URL.Query().Get("pageVersion"),
		ViewportID:    r.URL.Query().Get("viewportId"),
		EngineVersion: r.URL.Query().Get("engineVersion"),
	}
	q.Zoom = parseFloatDefault(r.URL.Query().Get("zoom"), 0)
	combo, ok := s.st.GetCombo(q.PageID, q.PageVersion, q.ViewportID, q.EngineVersion, q.Zoom)
	if !ok {
		// 409 tells the client its request versions do not match stored data
		// and the combination must be audited again.
		writeJSON(w, http.StatusConflict, map[string]string{
			"error":   "stale or missing combo",
			"pageId":  q.PageID,
			"action":  "rerun",
			"current": EngineVersion,
		})
		return
	}
	findings := s.st.FindingsByIDs(combo.FindingIDs)
	writeJSON(w, http.StatusOK, map[string]any{"combo": combo, "findings": findings})
}

type auditPost struct {
	Combo    *store.ComboResult `json:"combo"`
	Findings []*store.Finding   `json:"findings"`
}

func (s *Server) postAudit(w http.ResponseWriter, r *http.Request) {
	var req auditPost
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Combo == nil || req.Combo.PageID == "" || req.Combo.ViewportID == "" {
		writeError(w, http.StatusBadRequest, "combo.pageId and combo.viewportId are required")
		return
	}
	page, err := s.st.GetPage(req.Combo.PageID)
	if err != nil {
		writeError(w, http.StatusNotFound, "unknown page")
		return
	}
	// Never trust client-supplied versions: derive them server-side so a
	// result can only ever describe the content currently on disk.
	req.Combo.PageVersion = page.Version
	req.Combo.EngineVersion = EngineVersion
	for _, f := range req.Findings {
		f.PageID = req.Combo.PageID
		f.PageVersion = page.Version
		f.ViewportID = req.Combo.ViewportID
		f.Zoom = req.Combo.Zoom
	}
	saved, err := s.st.SaveCombo(req.Combo, req.Findings)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"findings": saved})
}

func (s *Server) listFindings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.st.ListFindings(r.URL.Query().Get("status")))
}

type findingStatusRequest struct {
	Status string `json:"status"`
}

func (s *Server) updateFinding(w http.ResponseWriter, r *http.Request) {
	var req findingStatusRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Status != "open" && req.Status != "resolved" {
		writeError(w, http.StatusBadRequest, "status must be open or resolved")
		return
	}
	finding, err := s.st.SetFindingStatus(r.PathValue("id"), req.Status)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, finding)
}

func (s *Server) cleanup(w http.ResponseWriter, _ *http.Request) {
	removed, err := s.st.Cleanup()
	if errors.Is(err, store.ErrUnresolved) {
		writeError(w, http.StatusConflict, "unresolved findings remain; cleanup is blocked until they are resolved")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"removed": removed})
}

func (s *Server) snapshot(w http.ResponseWriter, _ *http.Request) {
	state := s.st.Snapshot()
	keys := make([]string, 0, len(state.Combos))
	for k := range state.Combos {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	writeJSON(w, http.StatusOK, map[string]any{
		"pages":     state.Pages,
		"findings":  state.Findings,
		"combos":    state.Combos,
		"comboKeys": keys,
	})
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 4<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func parseFloatDefault(raw string, fallback float64) float64 {
	if raw == "" {
		return fallback
	}
	var v float64
	if _, err := fmt.Sscanf(raw, "%g", &v); err != nil {
		return fallback
	}
	return v
}
