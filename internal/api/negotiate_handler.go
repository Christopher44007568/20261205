package api

import (
	"encoding/json"
	"net/http"

	"language-negotiation-sim/internal/negotiate"
)

const maxRequestBody = 1 << 20

// NegotiatePayload wraps the engine request with the HTTP-only fault switch.
type NegotiatePayload struct {
	negotiate.Request
	Fault string `json:"fault,omitempty"`
	Fail  string `json:"fail,omitempty"`
}

func (s *Server) handleNegotiate(w http.ResponseWriter, r *http.Request) {
	var payload NegotiatePayload
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBody))
	if err := dec.Decode(&payload); err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST", "请求体不是合法 JSON: "+err.Error(), "", false)
		return
	}
	q := r.URL.Query()
	if payload.Fault == "" {
		payload.Fault = payload.Fail
	}
	for _, key := range []string{"fault", "fail", "failure"} {
		if v := q.Get(key); v != "" {
			payload.Fault = v
			break
		}
	}

	version, known := negotiate.NormalizeVersion(payload.Version)
	if !known {
		writeJSON(w, http.StatusBadRequest, Envelope{
			OK: false, SchemaVersion: SchemaVersion, RequestID: newRequestID(),
			ServedBy: "go-language-negotiation",
			Error: &ErrorBody{
				Code: "UNKNOWN_VERSION", Message: "不支持的协商版本: " + payload.Version,
				Version: payload.Version, Retryable: false,
			},
			Data: map[string]any{"supported": negotiate.SupportedVersions()},
		})
		return
	}
	payload.Version = version

	if spec, ok := faultSpecFor(payload.Fault); ok {
		writeJSON(w, spec.Status, Envelope{
			OK: false, SchemaVersion: SchemaVersion, RequestID: newRequestID(),
			ServedBy: "go-language-negotiation",
			Error: &ErrorBody{
				Code: spec.Code, Message: spec.Message, Version: version,
				Fault: payload.Fault, Retryable: spec.Retryable,
			},
		})
		return
	}

	result := s.Engine.Negotiate(payload.Request)
	writeData(w, http.StatusOK, result)
}

func (s *Server) handleRefreshStart(w http.ResponseWriter, r *http.Request) {
	var req negotiate.Request
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBody))
	if err := dec.Decode(&req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST", "请求体不是合法 JSON: "+err.Error(), "", false)
		return
	}
	id := s.Jobs.Start(req)
	writeData(w, http.StatusAccepted, map[string]any{
		"jobId":  id,
		"status": JobRunning,
		"poll":   "/api/refresh/jobs/" + id,
	})
}

func (s *Server) handleRefreshJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	view, ok := s.Jobs.Snapshot(id)
	if !ok {
		writeAPIError(w, http.StatusNotFound, "JOB_NOT_FOUND", "后台刷新任务不存在: "+id, "", false)
		return
	}
	writeData(w, http.StatusOK, view)
}
