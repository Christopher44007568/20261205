package orientation

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"time"
)

// Server wires the Controller to HTTP routes and the embedded demo page.
type Server struct {
	ctrl *Controller
	mux  *http.ServeMux
}

// NewServer creates the HTTP server. webFS may be nil to disable static assets.
func NewServer(ctrl *Controller, webFS fs.FS) *Server {
	s := &Server{ctrl: ctrl, mux: http.NewServeMux()}
	s.routes(webFS)
	return s
}

// Handler returns the routed HTTP handler.
func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) routes(webFS fs.FS) {
	m := s.mux
	m.HandleFunc("GET /api/health", s.handleHealth)
	m.HandleFunc("GET /api/meta", s.handleMeta)
	m.HandleFunc("GET /api/orientation/samples", s.handleListSamples)
	m.HandleFunc("GET /api/orientation/samples/{id}", s.handleGetSample)
	m.HandleFunc("DELETE /api/orientation/samples/{id}", s.handleRemoveSample)
	m.HandleFunc("POST /api/orientation/evaluate", s.handleEvaluate)
	m.HandleFunc("POST /api/orientation/batch", s.handleBatch)
	m.HandleFunc("POST /api/orientation/decisions/{id}/confirm", s.handleConfirm)
	m.HandleFunc("GET /api/orientation/decisions", s.handleListDecisions)
	m.HandleFunc("GET /api/orientation/records", s.handleListRecords)
	m.HandleFunc("GET /api/orientation/archive", s.handleListArchive)
	m.HandleFunc("GET /api/orientation/logs", s.handleListLogs)
	m.HandleFunc("GET /api/orientation/logs/reconstruct", s.handleReconstruct)
	m.HandleFunc("POST /api/orientation/reset", s.handleReset)

	if webFS != nil {
		m.Handle("GET /", http.FileServerFS(webFS))
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeAPIError(w http.ResponseWriter, status int, code, message string, location string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]any{
			"code":     code,
			"message":  message,
			"location": location,
		},
	})
}

func (s *Server) writeControllerError(w http.ResponseWriter, err error) {
	var fe *FieldError
	if errors.As(err, &fe) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": fe})
		return
	}
	var nf *NotFoundError
	if errors.As(err, &nf) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": nf})
		return
	}
	log.Printf("orientation controller internal error: %v", err)
	writeAPIError(w, http.StatusInternalServerError, "INTERNAL", "服务器内部错误", "internal/orientation/server.go")
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		fe := NewFieldError("decode-request", "body", "BAD_JSON", err.Error())
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": fe})
		return false
	}
	return true
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"service": "screen-orientation-response-controller",
		"name":    "屏幕方向响应控制器",
		"status":  "ok",
		"version": "1.0.0",
		"time":    time.Now().UTC(),
	})
}

func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"controller":   "screen-orientation-response-controller",
		"name":         "屏幕方向响应控制器",
		"adapterScope": "local-demo-page-only",
		"policy": []string{
			"方向 API 可用、未锁定且类型可识别时，以 screen.orientation 为权威来源",
			"浏览器不支持方向 API 时，使用视口尺寸变化作为候选，来源标注 api-unsupported",
			"系统旋转锁定时忽略陈旧的 API 方向，使用尺寸候选，来源标注 rotation-locked",
			"任意尺寸变化后重新测量布局与画布坐标，不沿用锁定期间的旧坐标",
			"旋转过渡期间加操作锁，保留当前步骤与输入内容",
		},
		"sources": []map[string]string{
			{"source": "orientation-api", "label": SourceLabel(SourceOrientationAPI, "")},
			{"source": "size-fallback", "reason": string(ReasonAPIUnsupported), "label": SourceLabel(SourceSizeFallback, ReasonAPIUnsupported)},
			{"source": "size-fallback", "reason": string(ReasonRotationLocked), "label": SourceLabel(SourceSizeFallback, ReasonRotationLocked)},
			{"source": "size-fallback", "reason": string(ReasonSizeChange), "label": SourceLabel(SourceSizeFallback, ReasonSizeChange)},
		},
		"workflow": []string{"samples", "evaluate", "batch", "confirm", "archive", "logs/reconstruct"},
	})
}

func (s *Server) handleListSamples(w http.ResponseWriter, r *http.Request) {
	samples := s.ctrl.ListSamples()
	writeJSON(w, http.StatusOK, map[string]any{
		"controller": "screen-orientation-response-controller",
		"name":       "屏幕方向响应控制器",
		"count":      len(samples),
		"samples":    samples,
	})
}

func (s *Server) handleGetSample(w http.ResponseWriter, r *http.Request) {
	sample, err := s.ctrl.GetSample(r.PathValue("id"))
	if err != nil {
		s.writeControllerError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sample)
}

func (s *Server) handleRemoveSample(w http.ResponseWriter, r *http.Request) {
	entry, err := s.ctrl.RemoveSample(r.PathValue("id"))
	if err != nil {
		s.writeControllerError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": true, "sampleId": entry.SampleID, "logEntry": entry})
}

func (s *Server) handleEvaluate(w http.ResponseWriter, r *http.Request) {
	var req EvaluateRequest
	if !decodeBody(w, r, &req) {
		return
	}
	result, err := s.ctrl.Evaluate(req)
	if err != nil {
		s.writeControllerError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleBatch(w http.ResponseWriter, r *http.Request) {
	var req BatchRequest
	if !decodeBody(w, r, &req) {
		return
	}
	result, err := s.ctrl.Batch(req)
	if err != nil {
		s.writeControllerError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleConfirm(w http.ResponseWriter, r *http.Request) {
	note := ""
	if r.ContentLength != 0 {
		var body struct {
			Note string `json:"note"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		note = body.Note
	}
	dec, err := s.ctrl.Confirm(r.PathValue("id"), note)
	if err != nil {
		s.writeControllerError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"confirmed": true, "decision": dec})
}

func (s *Server) handleListDecisions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"count": len(s.ctrl.ListDecisions()), "decisions": s.ctrl.ListDecisions()})
}

func (s *Server) handleListRecords(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"count": len(s.ctrl.ListRecords()), "records": s.ctrl.ListRecords()})
}

func (s *Server) handleListArchive(w http.ResponseWriter, r *http.Request) {
	archive := s.ctrl.ListArchive()
	writeJSON(w, http.StatusOK, map[string]any{"count": len(archive), "archive": archive})
}

func (s *Server) handleListLogs(w http.ResponseWriter, r *http.Request) {
	if recordID := r.URL.Query().Get("recordId"); recordID != "" {
		entries := s.ctrl.Log().ForRecord(recordID)
		writeJSON(w, http.StatusOK, map[string]any{"recordId": recordID, "count": len(entries), "entries": entries})
		return
	}
	entries := s.ctrl.ListLogs()
	writeJSON(w, http.StatusOK, map[string]any{"count": len(entries), "entries": entries})
}

func (s *Server) handleReconstruct(w http.ResponseWriter, r *http.Request) {
	recordID := r.URL.Query().Get("recordId")
	if recordID == "" {
		writeAPIError(w, http.StatusBadRequest, "MISSING_RECORD_ID", "查询参数 recordId 必填", "internal/orientation/server.go:handleReconstruct")
		return
	}
	writeJSON(w, http.StatusOK, s.ctrl.Reconstruct(recordID))
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	if err := s.ctrl.Reset(); err != nil {
		s.writeControllerError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reset": true, "samples": len(s.ctrl.ListSamples())})
}

// statusRecorder captures the response status for request logging.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// LoggingMiddleware logs one line per request with method, path, status and latency.
func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		rec.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(rec, r)
		log.Printf("%s %s -> %d (%s)", r.Method, r.URL.RequestURI(), rec.status, time.Since(start).Round(time.Millisecond))
	})
}
