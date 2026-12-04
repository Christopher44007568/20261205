package server

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"placeholderchecker/internal/placeholder"
)

type Server struct {
	store   *SessionStore
	mux     *http.ServeMux
	idSeq   int64
	idMu    chan struct{}
	timeout time.Duration
}

func New(store *SessionStore) *Server {
	s := &Server{
		store:   store,
		mux:     http.NewServeMux(),
		idMu:    make(chan struct{}, 1),
		timeout: 2500 * time.Millisecond,
	}
	s.idMu <- struct{}{}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/fixtures", s.listFixtures)
	s.mux.HandleFunc("GET /api/fixtures/{id}", s.getFixture)
	s.mux.HandleFunc("POST /api/sessions", s.createSession)
	s.mux.HandleFunc("GET /api/sessions/{id}", s.getSession)
	s.mux.HandleFunc("POST /api/sessions/{id}/check", s.check)
	s.mux.HandleFunc("POST /api/sessions/{id}/version", s.switchVersion)
	s.mux.HandleFunc("POST /api/sessions/{id}/end", s.endSession)
	s.mux.HandleFunc("GET /api/sessions/{id}/export", s.exportTranslation)
	s.mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
}

type apiError struct {
	Error   string `json:"error"`
	Code    string `json:"code"`
	Session bool   `json:"sessionEnded,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, apiError{Error: message, Code: code})
}

func (s *Server) listFixtures(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"fixtures": Fixtures})
}

func (s *Server) getFixture(w http.ResponseWriter, r *http.Request) {
	fixture := findFixture(r.PathValue("id"))
	if fixture == nil {
		writeError(w, http.StatusNotFound, "fixture_not_found", "备选数据不存在")
		return
	}
	writeJSON(w, http.StatusOK, fixture)
}

type createSessionRequest struct {
	FixtureID string `json:"fixtureId"`
	Version   string `json:"version"`
}

type sessionResponse struct {
	Session State               `json:"session"`
	Report  *placeholder.Report `json:"report,omitempty"`
}

func (s *Server) createSession(w http.ResponseWriter, r *http.Request) {
	var req createSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "请求体无法解析")
		return
	}
	fixture := findFixture(req.FixtureID)
	if fixture == nil {
		writeError(w, http.StatusNotFound, "fixture_not_found", "备选数据不存在")
		return
	}
	version := req.Version
	if version == "" {
		version = fixture.Versions[0].Version
	}
	source := fixture.Versions[0].Source
	for _, item := range fixture.Versions {
		if item.Version == version {
			source = item.Source
		}
	}

	<-s.idMu
	s.idSeq++
	id := "sess-" + strconv.FormatInt(s.idSeq, 10)
	s.idMu <- struct{}{}

	session := s.store.Create(id, fixture.ID, version, source, fixture.Translation)
	report := placeholder.Check(source, fixture.Translation)
	_, _ = session.ApplyCheck(1, source, fixture.Translation, report)

	writeJSON(w, http.StatusCreated, sessionResponse{Session: session.Snapshot(), Report: report})
}

func (s *Server) sessionOrError(w http.ResponseWriter, id string) *Session {
	session, err := s.store.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "session_not_found", "会话不存在")
		return nil
	}
	return session
}

type checkRequest struct {
	Source       string `json:"source"`
	Translation  string `json:"translation"`
	BaseRevision int64  `json:"baseRevision"`
}

func (s *Server) check(w http.ResponseWriter, r *http.Request) {
	session := s.sessionOrError(w, r.PathValue("id"))
	if session == nil {
		return
	}

	var req checkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "请求体无法解析")
		return
	}

	// 先做状态守卫：已结束会话或过期请求必须被拒绝，不能被异常模拟掩盖。
	snapshot := session.Snapshot()
	if snapshot.Ended {
		s.writeStateError(w, ErrSessionEnded)
		return
	}
	if req.BaseRevision != 0 && req.BaseRevision != snapshot.Revision {
		s.writeStateError(w, ErrStaleRequest)
		return
	}

	fixture := findFixture(session.FixtureID)
	if fixture != nil {
		if !s.applyFailure(w, r, fixture.Failure) {
			return
		}
	}

	report := placeholder.Check(req.Source, req.Translation)
	updated, err := session.ApplyCheck(req.BaseRevision, req.Source, req.Translation, report)
	if err != nil {
		s.writeStateError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sessionResponse{Session: updated, Report: report})
}

type versionRequest struct {
	Version string `json:"version"`
}

func (s *Server) switchVersion(w http.ResponseWriter, r *http.Request) {
	session := s.sessionOrError(w, r.PathValue("id"))
	if session == nil {
		return
	}
	fixture := findFixture(session.FixtureID)
	if fixture == nil {
		writeError(w, http.StatusNotFound, "fixture_not_found", "备选数据不存在")
		return
	}
	var req versionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "请求体无法解析")
		return
	}
	source := ""
	for _, item := range fixture.Versions {
		if item.Version == req.Version {
			source = item.Source
		}
	}
	if source == "" {
		writeError(w, http.StatusNotFound, "version_not_found", "源文版本不存在")
		return
	}
	updated, err := session.SwitchVersion(req.Version, source)
	if err != nil {
		s.writeStateError(w, err)
		return
	}
	// 切换版本即重新映射占位符：基于新源文立即重新检查。
	report := placeholder.Check(source, updated.Translation)
	writeJSON(w, http.StatusOK, sessionResponse{Session: updated, Report: report})
}

func (s *Server) endSession(w http.ResponseWriter, r *http.Request) {
	session := s.sessionOrError(w, r.PathValue("id"))
	if session == nil {
		return
	}
	updated, err := session.End()
	if err != nil {
		s.writeStateError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"session": updated})
}

func (s *Server) getSession(w http.ResponseWriter, r *http.Request) {
	session := s.sessionOrError(w, r.PathValue("id"))
	if session == nil {
		return
	}
	resp := sessionResponse{Session: session.Snapshot()}
	if report := session.LastReport(); report != nil {
		resp.Report = report
	}
	writeJSON(w, http.StatusOK, resp)
}

// exportTranslation 只导出译者当前输入的原文，绝不自动补齐缺失变量或标签。
func (s *Server) exportTranslation(w http.ResponseWriter, r *http.Request) {
	session := s.sessionOrError(w, r.PathValue("id"))
	if session == nil {
		return
	}
	snapshot := session.Snapshot()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="translation.txt"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(snapshot.Translation))
}

func (s *Server) writeStateError(w http.ResponseWriter, err error) {
	switch err {
	case ErrSessionEnded:
		writeJSON(w, http.StatusConflict, apiError{
			Error: err.Error(), Code: "session_ended", Session: true,
		})
	case ErrStaleRequest:
		writeError(w, http.StatusConflict, "stale_revision", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
	}
}

// applyFailure 模拟异常流程；返回 false 表示已写出响应，调用方应终止处理。
func (s *Server) applyFailure(w http.ResponseWriter, r *http.Request, failure FailureMode) bool {
	switch failure.Type {
	case "error":
		status := failure.StatusCode
		if status == 0 {
			status = http.StatusInternalServerError
		}
		writeError(w, status, "simulated_error", failure.Message)
		return false
	case "empty":
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(""))
		return false
	case "timeout":
		delay := time.Duration(failure.DelayMs) * time.Millisecond
		if delay == 0 {
			delay = 3 * time.Second
		}
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-r.Context().Done():
			writeError(w, 499, "client_closed", "客户端已取消请求")
			return false
		case <-timer.C:
		}
	}
	return true
}
