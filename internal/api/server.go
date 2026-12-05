package api

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"

	"overflowlab/internal/lab"
	"overflowlab/web"
)

type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type ErrorEnvelope struct {
	OK    bool      `json:"ok"`
	Error *APIError `json:"error"`
}

type InstanceEnvelope struct {
	OK       bool         `json:"ok"`
	Instance lab.Instance `json:"instance"`
}

type SampleEnvelope struct {
	OK              bool       `json:"ok"`
	Sample          lab.Sample `json:"sample"`
	CatalogRevision int64      `json:"catalog_revision"`
}

type Server struct {
	catalog *lab.Catalog
	logger  *log.Logger
}

func New(catalog *lab.Catalog, logger *log.Logger) http.Handler {
	s := &Server{catalog: catalog, logger: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/instances", s.instance)
	mux.HandleFunc("GET /api/samples", s.samples)
	mux.HandleFunc("PUT /api/samples/{id}", s.updateSample)
	mux.HandleFunc("GET /", s.index)
	mux.Handle("GET /js/", http.FileServerFS(web.FS))
	mux.HandleFunc("GET /styles.css", s.styles)
	return withHeaders(mux)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "service": "overflowlab"})
}

func (s *Server) instance(w http.ResponseWriter, r *http.Request) {
	instance, err := s.catalog.Snapshot(r.URL.Query().Get("sample_id"))
	if err != nil {
		writeCatalogError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, InstanceEnvelope{OK: true, Instance: instance})
}

func (s *Server) samples(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "samples": s.catalog.Samples()})
}

func (s *Server) updateSample(w http.ResponseWriter, r *http.Request) {
	var update lab.SampleUpdate
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&update); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "请求体必须是合法的样例 JSON")
		return
	}
	if err := ensureBodyEOF(decoder); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "请求体只能包含一个 JSON 对象")
		return
	}

	sample, err := s.catalog.UpdateSample(r.PathValue("id"), update)
	if err != nil {
		writeCatalogError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, SampleEnvelope{
		OK: true, Sample: sample, CatalogRevision: s.catalog.Revision(),
	})
}

func (s *Server) index(w http.ResponseWriter, _ *http.Request) {
	content, err := web.FS.ReadFile("index.html")
	if err != nil {
		http.Error(w, "index unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(content)
}

func (s *Server) styles(w http.ResponseWriter, r *http.Request) {
	content, err := web.FS.ReadFile("styles.css")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(content)
}

func writeCatalogError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, lab.ErrSampleNotFound):
		writeError(w, http.StatusNotFound, "sample_not_found", "本地组件样例不存在")
	case errors.Is(err, lab.ErrRevisionStale):
		writeError(w, http.StatusConflict, "revision_stale", "样例已被其他编辑更新，请重新加载")
	case errors.Is(err, lab.ErrSampleInvalid):
		writeError(w, http.StatusUnprocessableEntity, "sample_invalid", "样例内容为空或超出大小限制")
	case errors.Is(err, lab.ErrTextUntouched):
		writeError(w, http.StatusConflict, "text_untouched", "样例内容没有变化")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "服务内部错误")
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, ErrorEnvelope{OK: false, Error: &APIError{Code: code, Message: message}})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func ensureBodyEOF(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); err == io.EOF {
		return nil
	}
	return errors.New("extra JSON")
}

func withHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Access-Control-Allow-Origin", "*")
		}
		next.ServeHTTP(w, r)
	})
}
