package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"language-negotiation-sim/internal/gitinfo"
)

func (s *Server) handleGitOverview(w http.ResponseWriter, r *http.Request) {
	if s.Git == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "GIT_UNAVAILABLE", "Git 版本核查服务未启用", "", true)
		return
	}
	writeData(w, http.StatusOK, s.Git.Overview())
}

func (s *Server) handleGitCompare(w http.ResponseWriter, r *http.Request) {
	if s.Git == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "GIT_UNAVAILABLE", "Git 版本核查服务未启用", "", true)
		return
	}
	base := r.URL.Query().Get("base")
	head := r.URL.Query().Get("head")
	if base == "" {
		base = gitinfo.BaselineShort
	}
	if head == "" {
		head = gitinfo.RegionBranch
	}
	report, err := s.Git.Compare(base, head)
	if err != nil {
		if refErr := gitinfo.ValidateRef(base); refErr != nil {
			writeAPIError(w, http.StatusBadRequest, "INVALID_REF", refErr.Error(), "", false)
			return
		}
		if refErr := gitinfo.ValidateRef(head); refErr != nil {
			writeAPIError(w, http.StatusBadRequest, "INVALID_REF", refErr.Error(), "", false)
			return
		}
		writeAPIError(w, http.StatusNotFound, "COMPARE_FAILED", "无法比对 "+base+".."+head+": "+err.Error(), "", false)
		return
	}
	writeData(w, http.StatusOK, report)
}

func (s *Server) handleGitRestore(w http.ResponseWriter, r *http.Request) {
	if s.Git == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "GIT_UNAVAILABLE", "Git 版本核查服务未启用", "", true)
		return
	}
	var req gitinfo.RestoreRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBody))
	if err := dec.Decode(&req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST", "请求体不是合法 JSON: "+err.Error(), "", false)
		return
	}
	result, err := s.Git.Restore(req)
	if err != nil {
		var gate *gitinfo.GateError
		if errors.As(err, &gate) {
			writeJSON(w, http.StatusConflict, Envelope{
				OK: false, SchemaVersion: SchemaVersion, RequestID: newRequestID(),
				ServedBy: "go-language-negotiation",
				Error: &ErrorBody{
					Code: "COMPARE_GATE_REQUIRED", Message: gate.Reason, Retryable: false,
				},
				Data: map[string]any{"missing": gate.Missing},
			})
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "RESTORE_FAILED", err.Error(), "", true)
		return
	}
	writeData(w, http.StatusOK, result)
}
