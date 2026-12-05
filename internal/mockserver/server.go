// Package mockserver implements the Go mock HTTP server for the dynamic
// language-pack loader. It serves versioned manifests and module resources
// from embedded/local static files, marks every response with the manifest
// version via headers and body fields, and provides deterministic fault
// injection plus a request log for repeatable retry tests.
package mockserver

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"

	"langpackloader/internal/langpack"
)

// Config wires the static resource files and optional bundled web/fallback FS.
type Config struct {
	// PackFS root contains manifest.v1.json, manifest.v2.json and
	// <manifest-version>/<lang>/<module>.json.
	PackFS fs.FS
	// WebFS optionally serves the browser workbench at "/".
	WebFS fs.FS
	// FallbackFS optionally serves local fallback JSON at /local-fallback/.
	FallbackFS fs.FS
}

// Server is the mock language-pack server.
type Server struct {
	cfg  Config
	ctrl *FaultController
	mux  *http.ServeMux
}

// New creates a Server and registers routes.
func New(cfg Config) *Server {
	s := &Server{cfg: cfg, ctrl: NewFaultController(), mux: http.NewServeMux()}
	s.routes()
	return s
}

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler { return s.mux }

// Controller exposes the fault controller for tests/diagnostics.
func (s *Server) Controller() *FaultController { return s.ctrl }

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/manifest", s.handleManifest)
	s.mux.HandleFunc("GET /langpack/{version}/{lang}/{module}", s.handleModule)
	s.mux.HandleFunc("POST /mock/control", s.handleControl)
	s.mux.HandleFunc("GET /mock/state", s.handleState)
	s.mux.HandleFunc("POST /mock/reset", s.handleReset)
	s.mux.HandleFunc("GET /local-fallback/{lang}", s.handleFallback)
	if s.cfg.WebFS != nil {
		s.mux.Handle("GET /", http.FileServer(http.FS(s.cfg.WebFS)))
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// errorEnvelope is the explicit failure shape the loader understands.
type errorEnvelope struct {
	OK    bool         `json:"ok"`
	Error errorPayload `json:"error"`
}

type errorPayload struct {
	Code     string `json:"code"`
	Resource string `json:"resource"`
	Message  string `json:"message"`
}

func writeAPIError(w http.ResponseWriter, status int, code, resource, message string, version string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if version != "" {
		w.Header().Set("X-LangPack-Version", version)
		w.Header().Set("X-LangPack-Manifest", version)
	}
	if resource != "" {
		w.Header().Set("X-Resource-Name", resource)
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errorEnvelope{OK: false, Error: errorPayload{
		Code: code, Resource: resource, Message: message,
	}})
}

// NormalizeVersionQuery maps "" -> v2 (latest), full "2026.12.05-v1" and
// short "v1" to the manifest file suffix.
func NormalizeVersionQuery(q string) string {
	q = strings.TrimSpace(q)
	if q == "" {
		return "v2"
	}
	if strings.HasPrefix(q, "v") && len(q) <= 4 {
		return q
	}
	if i := strings.LastIndex(q, "-v"); i >= 0 {
		return q[i+1:]
	}
	return q
}

func (s *Server) handleManifest(w http.ResponseWriter, r *http.Request) {
	short := NormalizeVersionQuery(r.URL.Query().Get("version"))
	name := "manifest." + short + ".json"
	body, err := fs.ReadFile(s.cfg.PackFS, name)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, langpack.CodeBadManifest, name,
			"manifest version not found: "+short, "")
		return
	}
	var m langpack.Manifest
	_ = json.Unmarshal(body, &m)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-LangPack-Schema", m.Schema)
	w.Header().Set("X-LangPack-Version", m.Version)
	w.Header().Set("X-LangPack-Manifest", m.Version)
	w.Header().Set("X-Resource-Name", name)
	w.Header().Set("X-LangPack-Source", "mock-server")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (s *Server) handleModule(w http.ResponseWriter, r *http.Request) {
	version := r.PathValue("version")
	lang := r.PathValue("lang")
	moduleFile := r.PathValue("module")
	moduleID := strings.TrimSuffix(moduleFile, ".json")
	resource := "langpack/" + version + "/" + lang + "/" + moduleFile
	key := lang + "/" + moduleID

	action, faultStatus, faultCode := s.ctrl.Evaluate(key)
	switch action {
	case "missing":
		s.ctrl.Record(RequestRecord{Method: r.Method, Path: r.URL.Path, Resource: resource, Outcome: "missing", Status: http.StatusNotFound})
		writeAPIError(w, http.StatusNotFound, langpack.CodeNotFound, resource,
			"语言模块资源缺失（mock 注入）："+resource, version)
		return
	case "fail":
		s.ctrl.Record(RequestRecord{Method: r.Method, Path: r.URL.Path, Resource: resource, Outcome: "fail", Status: faultStatus})
		writeAPIError(w, faultStatus, faultCode, resource,
			"mock 注入的模块加载失败："+key, version)
		return
	}

	rel := version + "/" + lang + "/" + moduleFile
	body, err := fs.ReadFile(s.cfg.PackFS, rel)
	if err != nil {
		s.ctrl.Record(RequestRecord{Method: r.Method, Path: r.URL.Path, Resource: resource, Outcome: "not-found", Status: http.StatusNotFound})
		writeAPIError(w, http.StatusNotFound, langpack.CodeNotFound, resource,
			"语言模块资源不存在："+resource, version)
		return
	}

	var pack langpack.ModulePack
	_ = json.Unmarshal(body, &pack)
	respVersion := pack.ManifestVersion
	if respVersion == "" {
		respVersion = version
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-LangPack-Schema", pack.Schema)
	w.Header().Set("X-LangPack-Version", respVersion)
	w.Header().Set("X-LangPack-Manifest", respVersion)
	w.Header().Set("X-Resource-Name", resource)
	w.Header().Set("X-LangPack-Source", "mock-server")
	w.Header().Set("X-Module-Revision", itoa(pack.Revision))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
	s.ctrl.Record(RequestRecord{Method: r.Method, Path: r.URL.Path, Resource: resource, Outcome: "ok", Status: http.StatusOK})
}

func (s *Server) handleControl(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Faults []Fault `json:"faults"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST", "mock/control", "invalid JSON: "+err.Error(), "")
		return
	}
	s.ctrl.Configure(req.Faults)
	views, _ := s.ctrl.Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "faults": views})
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	views, records := s.ctrl.Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "faults": views, "requests": records})
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	s.ctrl.Reset()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleFallback(w http.ResponseWriter, r *http.Request) {
	if s.cfg.FallbackFS == nil {
		writeAPIError(w, http.StatusNotFound, "FALLBACK_UNAVAILABLE", r.PathValue("lang"), "fallback FS not configured", "")
		return
	}
	name := r.PathValue("lang")
	if !strings.HasSuffix(name, ".json") {
		name += ".json"
	}
	body, err := fs.ReadFile(s.cfg.FallbackFS, name)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, langpack.CodeNotFound, "fallback/"+name, "本地回退资源不存在："+name, "fallback")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-LangPack-Version", "local-fallback")
	w.Header().Set("X-LangPack-Source", "local-fallback")
	w.Header().Set("X-Resource-Name", "testdata/fallback/"+name)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
