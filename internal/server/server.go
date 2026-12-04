package server

import (
	"encoding/json"
	"net/http"

	"shortcut-hinter/internal/engine"
	"shortcut-hinter/internal/model"
	"shortcut-hinter/internal/version"
	"shortcut-hinter/store"
)

// Server 组装引擎、本地存储与 HTTP 路由。
type Server struct {
	eng   *engine.Engine
	store *store.Store
}

func New(eng *engine.Engine, st *store.Store) *Server {
	return &Server{eng: eng, store: st}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/health", s.handleHealth)
	mux.HandleFunc("/api/v1/layouts", s.handleLayouts)
	mux.HandleFunc("/api/v1/resolve", s.handleResolve)
	mux.HandleFunc("/api/v1/conflicts", s.handleConflicts)
	mux.HandleFunc("/api/v1/hints", s.handleHintOverride)
	mux.HandleFunc("/api/v1/state", s.handleState)
	return mux
}

func writeEnvelope(w http.ResponseWriter, status int, echo string, data any, errResp *model.Error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(model.Envelope{
		Service:    version.ServiceName,
		Version:    version.Version,
		APIVersion: version.APIVersion,
		Echo:       echo,
		Data:       data,
		Error:      errResp,
	})
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeEnvelope(w, status, "", nil, &model.Error{Code: code, Message: message})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeEnvelope(w, http.StatusOK, r.URL.Query().Get("echo"), map[string]string{
		"service": version.ServiceName,
		"version": version.Version,
		"api":     version.APIVersion,
	}, nil)
}

func (s *Server) handleLayouts(w http.ResponseWriter, r *http.Request) {
	type layoutView struct {
		ID   string              `json:"id"`
		Name string              `json:"name"`
		Keys []model.PhysicalKey `json:"keys"`
	}
	var views []layoutView
	for _, id := range s.eng.Layouts() {
		ly, _ := s.eng.Layout(id)
		views = append(views, layoutView{ID: ly.ID, Name: ly.Name, Keys: ly.Keys})
	}
	writeEnvelope(w, http.StatusOK, "", views, nil)
}

func (s *Server) handleResolve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	var req model.ResolveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if req.Scope == "" {
		req.Scope = model.ScopePage
	}
	hints, err := s.eng.Resolve(req)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "resolve_failed", err.Error())
		return
	}
	// 记录最近上下文，关闭/重开界面后可恢复同一作用域。
	st := s.store.LoadState()
	st.Prefs = store.Prefs{
		LayoutID:  req.LayoutID,
		Language:  req.Language,
		IMEActive: req.IMEActive,
		Scope:     string(req.Scope),
		DialogID:  req.DialogID,
	}
	_ = s.store.SaveState(st)

	writeEnvelope(w, http.StatusOK, "", map[string]any{
		"scope": req.Scope,
		"hints": hints,
	}, nil)
}

func (s *Server) handleConflicts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	var req model.ResolveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	hints, err := s.eng.Resolve(req)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "resolve_failed", err.Error())
		return
	}
	var conflicts []model.Conflict
	for _, h := range hints {
		conflicts = append(conflicts, h.Conflicts...)
	}
	writeEnvelope(w, http.StatusOK, "", map[string]any{
		"scope":     req.Scope,
		"conflicts": conflicts,
	}, nil)
}

// hintOverrideRequest 修改提示文案；后端只更新文案，绝不重写 keymap 中的实际快捷键。
type hintOverrideRequest struct {
	BindingID string `json:"bindingId"`
	Language  string `json:"language"`
	Text      string `json:"text"`
}

func (s *Server) handleHintOverride(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET/POST")
		return
	}
	if r.Method == http.MethodGet {
		writeEnvelope(w, http.StatusOK, "", s.eng.HintOverrides(), nil)
		return
	}
	var req hintOverrideRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if err := s.eng.OverrideHintText(req.BindingID, req.Language, req.Text); err != nil {
		writeError(w, http.StatusInternalServerError, "override_failed", err.Error())
		return
	}
	st := s.store.LoadState()
	st.HintOverrides = s.eng.HintOverrides()
	if err := s.store.SaveState(st); err != nil {
		writeError(w, http.StatusInternalServerError, "persist_failed", err.Error())
		return
	}
	writeEnvelope(w, http.StatusOK, "", map[string]string{
		"bindingId": req.BindingID,
		"language":  req.Language,
		"text":      req.Text,
	}, nil)
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeEnvelope(w, http.StatusOK, "", s.store.LoadState(), nil)
}
