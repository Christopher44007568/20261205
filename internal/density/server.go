package density

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"
)

// Server exposes the density regulator over HTTP with the conventional JSON
// contract used by the local web console and by local retry tooling.
type Server struct {
	Reg *Regulator
}

// NewServer wraps a regulator.
func NewServer(reg *Regulator) *Server { return &Server{Reg: reg} }

// Handler builds the routed HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/density/state", s.handleState)
	mux.HandleFunc("GET /api/density/changes", s.handleChanges)
	mux.HandleFunc("POST /api/density/changes", s.handleSubmit)
	mux.HandleFunc("POST /api/density/reset", s.handleReset)
	mux.HandleFunc("GET /api/density/queue", s.handleQueue)
	mux.HandleFunc("POST /api/density/queue/drain", s.handleDrain)
	mux.HandleFunc("POST /api/density/queue/{id}/retry", s.handleRetry)
	mux.HandleFunc("GET /api/density/dependencies", s.handleDepsGet)
	mux.HandleFunc("POST /api/density/dependencies", s.handleDepsSet)
	mux.HandleFunc("POST /api/density/recover", s.handleRecover)
	return mux
}

type queueStats struct {
	Pending int `json:"pending"`
	Queued  int `json:"queued"`
	Applied int `json:"applied"`
}

type stateResponse struct {
	OK           bool      `json:"ok"`
	App          string    `json:"app"`
	ServerTime   time.Time `json:"serverTime"`
	State        `json:"-"`
	Active       string              `json:"active"`
	Preset       PresetID            `json:"preset"`
	Source       Source              `json:"source"`
	Tokens       Tokens              `json:"tokens"`
	Custom       *CustomRecord       `json:"custom,omitempty"`
	Revision     int64               `json:"revision"`
	Seq          int64               `json:"seq"`
	Presets      map[PresetID]Preset `json:"presets"`
	PresetOrder  []PresetID          `json:"presetOrder"`
	CustomBounds Tokens              `json:"customBounds"`
	CustomMax    Tokens              `json:"customMax"`
	Dependencies map[string]bool     `json:"dependencies"`
	Queue        []Change            `json:"queue"`
	QueueStats   queueStats          `json:"queueStats"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	st := s.Reg.State()
	q := s.Reg.Queue()
	changes := s.Reg.Changes()
	applied := 0
	for _, ch := range changes {
		if ch.Status == StatusApplied {
			applied++
		}
	}
	resp := stateResponse{
		OK: true, App: "density-console", ServerTime: time.Now(),
		Active: st.Active, Preset: st.Preset, Source: st.Source, Tokens: st.Tokens,
		Custom: st.Custom, Revision: st.Revision, Seq: st.Seq,
		Presets: Presets, PresetOrder: PresetOrder,
		CustomBounds: CustomBounds, CustomMax: CustomMax,
		Dependencies: s.Reg.Dependencies(), Queue: q,
		QueueStats: queueStats{Pending: len(q), Queued: len(q), Applied: applied},
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleChanges(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"items":   s.Reg.Changes(),
		"changes": s.Reg.Changes(),
	})
}

type changeResponse struct {
	OK         bool      `json:"ok"`
	Accepted   bool      `json:"accepted"`
	Replayed   bool      `json:"replayed,omitempty"`
	Status     string    `json:"status"`
	Queued     bool      `json:"queued"`
	Retryable  bool      `json:"retryable"`
	Change     Change    `json:"change"`
	ChangeID   string    `json:"changeId"`
	QueueID    string    `json:"queueId,omitempty"`
	Revision   int64     `json:"revision"`
	State      State     `json:"state"`
	Message    string    `json:"message"`
	ServerTime time.Time `json:"serverTime"`
}

func outcomeResponse(out *Outcome) changeResponse {
	resp := changeResponse{
		OK: true, Accepted: true, Replayed: out.Replayed,
		Status:     string(out.Change.Status),
		Queued:     out.Queued,
		Retryable:  out.Change.Retryable,
		Change:     out.Change,
		ChangeID:   out.Change.ID,
		Revision:   out.State.Revision,
		State:      out.State,
		ServerTime: time.Now(),
	}
	if out.Queued {
		resp.QueueID = out.Change.ID
		resp.Message = out.Change.ReasonText
	} else {
		resp.Message = appliedMessage(out.Change)
	}
	return resp
}

func appliedMessage(ch Change) string {
	switch ch.Kind {
	case KindCustom:
		return "自定义密度已生效并独立记录"
	case KindReset:
		if ch.ResetSource == SourceCustom {
			return "已清除自定义来源记录，预设档位记录保持不变"
		}
		return "已重置预设档位为默认标准，自定义记录保持不变"
	case KindRestore:
		return "已按恢复流程应用旧版本快照（新修订）"
	default:
		if p, ok := Presets[ch.Preset]; ok {
			return "密度已切换为" + p.Label + "档"
		}
		return "密度调节已生效"
	}
}

func (s *Server) handleSubmit(w http.ResponseWriter, r *http.Request) {
	var req SubmitRequest
	if !decodeBody(w, r, &req) {
		return
	}
	out, err := s.Reg.Submit(&req)
	if err != nil {
		s.writeError(w, err)
		return
	}
	status := http.StatusOK
	if out.Queued {
		status = http.StatusAccepted
	}
	writeJSON(w, status, outcomeResponse(out))
}

type resetRequest struct {
	Source      Source `json:"source"`
	ResetSource Source `json:"resetSource"`
	ClientID    string `json:"clientId"`
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	var req resetRequest
	if !decodeBody(w, r, &req) {
		return
	}
	src := req.Source
	if src == "" {
		src = req.ResetSource
	}
	if src == "" {
		src = SourcePreset
	}
	out, err := s.Reg.Submit(&SubmitRequest{
		Kind: KindReset, ResetSource: src, Source: src, ClientID: req.ClientID,
	})
	if err != nil {
		s.writeError(w, err)
		return
	}
	status := http.StatusOK
	if out.Queued {
		status = http.StatusAccepted
	}
	writeJSON(w, status, outcomeResponse(out))
}

func (s *Server) handleQueue(w http.ResponseWriter, r *http.Request) {
	q := s.Reg.Queue()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"items": q,
		"queue": q,
		"count": len(q),
		"stats": queueStats{Pending: len(q), Queued: len(q)},
	})
}

func (s *Server) handleRetry(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	out, err := s.Reg.Retry(id)
	if err != nil {
		s.writeError(w, err)
		return
	}
	status := http.StatusOK
	if out.Queued {
		status = http.StatusAccepted
	}
	writeJSON(w, status, outcomeResponse(out))
}

func (s *Server) handleDrain(w http.ResponseWriter, r *http.Request) {
	rep := s.Reg.Drain()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"applied":      rep.Applied,
		"pending":      rep.Pending,
		"appliedCount": len(rep.Applied),
		"pendingCount": len(rep.Pending),
		"state":        rep.State,
		"serverTime":   time.Now(),
	})
}

type depsSetRequest struct {
	Name         string          `json:"name"`
	Ready        *bool           `json:"ready"`
	Dependencies map[string]bool `json:"dependencies"`
}

func (s *Server) handleDepsGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "dependencies": s.Reg.Dependencies()})
}

func (s *Server) handleDepsSet(w http.ResponseWriter, r *http.Request) {
	var req depsSetRequest
	if !decodeBody(w, r, &req) {
		return
	}
	deps := s.Reg.Dependencies()
	if len(req.Dependencies) > 0 {
		for name, ready := range req.Dependencies {
			deps = s.Reg.SetDependency(name, ready)
		}
	} else {
		if req.Name == "" || req.Ready == nil {
			writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "需要提供 name 与 ready，或 dependencies 映射")
			return
		}
		deps = s.Reg.SetDependency(req.Name, *req.Ready)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "dependencies": deps})
}

type recoverRequest struct {
	RestoreRevision int64 `json:"restoreRevision"`
	DrainFirst      *bool `json:"drainFirst"`
}

func (s *Server) handleRecover(w http.ResponseWriter, r *http.Request) {
	var req recoverRequest
	if r.ContentLength != 0 {
		if !decodeBody(w, r, &req) {
			return
		}
	}
	opts := RecoverOptions{RestoreRevision: req.RestoreRevision, DrainFirst: true}
	if req.DrainFirst != nil {
		opts.DrainFirst = *req.DrainFirst
	}
	report, err := s.Reg.Recover(opts)
	if err != nil {
		if errors.Is(err, ErrNewerUnprocessed) {
			report.OK = false
			writeJSON(w, http.StatusConflict, report)
			return
		}
		s.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) writeError(w http.ResponseWriter, err error) {
	var conflict *ConflictError
	if errors.As(err, &conflict) {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok": false, "code": "revision_conflict", "error": err.Error(),
			"baseRevision": conflict.Base, "currentRevision": conflict.Current,
			"state": s.Reg.State(), "serverTime": time.Now(),
		})
		return
	}
	var notFound ErrNotFound
	if errors.As(err, &notFound) {
		writeErrorJSON(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	if errors.Is(err, ErrInvalidCustomSize) {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_custom_size", err.Error())
		return
	}
	if errors.Is(err, ErrInvalidRequest) {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	log.Printf("density server error: %v", err)
	writeErrorJSON(w, http.StatusInternalServerError, "internal_error", err.Error())
}

func writeErrorJSON(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"ok": false, "code": code, "error": msg, "serverTime": time.Now()})
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(dst); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_json", "请求体不是合法 JSON: "+err.Error())
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
