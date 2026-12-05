package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"legacy-locale-migration/internal/migration"
)

type envelope struct {
	Service    string        `json:"service"`
	Version    string        `json:"version"`
	APIVersion string        `json:"apiVersion"`
	Data       any           `json:"data,omitempty"`
	Error      *errorPayload `json:"error,omitempty"`
}

type errorPayload struct {
	Code      string         `json:"code"`
	Message   string         `json:"message"`
	Retryable bool           `json:"retryable"`
	Details   map[string]any `json:"details,omitempty"`
}

type stateResponse struct {
	migration.Snapshot
	Counts      migration.Counts      `json:"counts"`
	LegacyEntry migration.LegacyEntry `json:"legacy_entry"`
	History     []migration.RunRecord `json:"history"`
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	writeEnvelope(w, status, data, nil)
}

func writeAPIError(w http.ResponseWriter, err *migration.APIError) {
	writeEnvelope(w, err.Status, nil, err)
}

func writeEnvelope(w http.ResponseWriter, status int, data any, apiErr *migration.APIError) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	resp := envelope{Service: serviceName, Version: version, APIVersion: apiVersion, Data: data}
	if apiErr != nil {
		resp.Error = &errorPayload{
			Code: apiErr.Code, Message: apiErr.Message,
			Retryable: apiErr.Retryable, Details: apiErr.Details,
		}
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(resp)
}

func decodeJSON(r *http.Request, dst any) error {
	if r.Body == nil {
		return nil
	}
	err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(dst)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	st := s.engine.State()
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok", "module": serviceName, "phase": st.Phase, "revision": st.Revision,
	})
}

func (s *Server) statePayload() stateResponse {
	st := s.engine.State()
	legacy, _ := s.engine.LegacyEntry("language-settings", false)
	return stateResponse{
		Snapshot:    st,
		Counts:      migration.BuildPlan(st, nil).Counts,
		LegacyEntry: legacy,
		History:     s.engine.Runs(),
	}
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.statePayload())
}

func (s *Server) handlePlan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Overrides []migration.Override `json:"overrides"`
	}
	if r.Method == http.MethodPost {
		if err := decodeJSON(r, &req); err != nil {
			writeEnvelope(w, http.StatusBadRequest, nil,
				&migration.APIError{Status: 400, Code: "invalid_json", Message: "请求体不是合法 JSON"})
			return
		}
	}
	writeJSON(w, http.StatusOK, s.engine.Plan(req.Overrides))
}

func (s *Server) handleExecute(w http.ResponseWriter, r *http.Request) {
	var req migration.ExecuteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeEnvelope(w, http.StatusBadRequest, nil,
			&migration.APIError{Status: 400, Code: "invalid_json", Message: "请求体不是合法 JSON"})
		return
	}
	result, apiErr := s.engine.Execute(req)
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	if !result.Committed {
		writeEnvelope(w, http.StatusUnprocessableEntity, result, &migration.APIError{
			Status: 422, Code: "partial_failure", Retryable: true,
			Message: result.Message,
			Details: map[string]any{
				"committed": false, "rolled_back": true, "revision": result.Revision,
				"failed_items": result.FailedItems, "attempt": result.Attempt,
			},
		})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleConfirm(w http.ResponseWriter, r *http.Request) {
	var req migration.ConfirmRequest
	if err := decodeJSON(r, &req); err != nil {
		writeEnvelope(w, http.StatusBadRequest, nil,
			&migration.APIError{Status: 400, Code: "invalid_json", Message: "请求体不是合法 JSON"})
		return
	}
	confirmation, apiErr := s.engine.Confirm(req)
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"confirmation": confirmation,
		"state":        s.statePayload(),
	})
}

func (s *Server) handleCancel(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RunID string `json:"run_id"`
	}
	_ = decodeJSON(r, &req)
	result, apiErr := s.engine.Cancel(req.RunID)
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"cancel": result,
		"state":  s.statePayload(),
	})
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	s.engine.Reset()
	writeJSON(w, http.StatusOK, s.statePayload())
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, migration.History{Runs: s.engine.Runs()})
}

func (s *Server) handleSample(w http.ResponseWriter, r *http.Request) {
	attempt, _ := strconv.Atoi(r.URL.Query().Get("attempt"))
	sample := s.engine.Sample(attempt, r.URL.Query().Get("scenario"))
	writeJSON(w, http.StatusOK, sample)
}

func (s *Server) handleSampleRetry(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Attempt           int    `json:"attempt"`
		Scenario          string `json:"scenario"`
		PreviousSignature string `json:"previous_signature"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeEnvelope(w, http.StatusBadRequest, nil,
			&migration.APIError{Status: 400, Code: "invalid_json", Message: "请求体不是合法 JSON"})
		return
	}
	sample := s.engine.Sample(req.Attempt, req.Scenario)
	writeJSON(w, http.StatusOK, map[string]any{
		"sample": sample, "retryable": true, "deterministic": true,
		"matches_previous": sample.Signature == req.PreviousSignature,
	})
}

func (s *Server) handleEcho(w http.ResponseWriter, r *http.Request) {
	delay, _ := strconv.Atoi(r.URL.Query().Get("delay_ms"))
	if delay < 0 {
		delay = 0
	}
	if delay > 5000 {
		delay = 5000
	}
	if delay > 0 {
		time.Sleep(time.Duration(delay) * time.Millisecond)
	}
	label := r.URL.Query().Get("label")
	writeJSON(w, http.StatusOK, map[string]any{
		"drill": "late-response", "label": label, "delay_ms": delay,
		"state": s.statePayload(),
	})
}

func (s *Server) handleLegacyRead(w http.ResponseWriter, r *http.Request) {
	entry := r.URL.Query().Get("entry")
	result, apiErr := s.engine.LegacyEntry(entry, false)
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleLegacyWrite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Entry string `json:"entry"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeEnvelope(w, http.StatusBadRequest, nil,
			&migration.APIError{Status: 400, Code: "invalid_json", Message: "请求体不是合法 JSON"})
		return
	}
	result, apiErr := s.engine.LegacyEntry(req.Entry, true)
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
