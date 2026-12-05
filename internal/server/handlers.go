package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"lang-preference-inheritor/internal/inherit"
	"lang-preference-inheritor/internal/locale"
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

func writeJSON(w http.ResponseWriter, status int, data any) {
	writeEnvelope(w, status, data, nil)
}

func writeAPIError(w http.ResponseWriter, apiErr *inherit.APIError) {
	writeEnvelope(w, apiErr.Status, nil, apiErr)
}

func writeEnvelope(w http.ResponseWriter, status int, data any, apiErr *inherit.APIError) {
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
	_, state := s.store.Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "ok",
		"service":       serviceName,
		"version":       version,
		"apiVersion":    apiVersion,
		"contract":      inherit.ContractName,
		"contract_rev":  inherit.ContractRev,
		"store_version": state.StoreVersion,
		"time":          time.Now().Format(time.RFC3339),
	})
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.LiveReport())
}

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	var req inherit.RunInheritanceRequest
	if err := decodeJSON(r, &req); err != nil {
		writeEnvelope(w, http.StatusBadRequest, nil, &inherit.APIError{Status: 400, Code: "invalid_json", Message: "请求体不是合法 JSON"})
		return
	}
	report, apiErr := s.store.RunInheritance(req)
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleRetry(w http.ResponseWriter, r *http.Request) {
	var req inherit.RetryInheritanceRequest
	if err := decodeJSON(r, &req); err != nil {
		writeEnvelope(w, http.StatusBadRequest, nil, &inherit.APIError{Status: 400, Code: "invalid_json", Message: "请求体不是合法 JSON"})
		return
	}
	report, _, apiErr := s.store.RetryInheritance(req)
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleResolve(w http.ResponseWriter, r *http.Request) {
	var req inherit.ResolveItemRequest
	if err := decodeJSON(r, &req); err != nil {
		writeEnvelope(w, http.StatusBadRequest, nil, &inherit.APIError{Status: 400, Code: "invalid_json", Message: "请求体不是合法 JSON"})
		return
	}
	report, apiErr := s.store.ResolveItem(req)
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleWriteback(w http.ResponseWriter, r *http.Request) {
	var req inherit.WritebackRequest
	if err := decodeJSON(r, &req); err != nil {
		writeEnvelope(w, http.StatusBadRequest, nil, &inherit.APIError{Status: 400, Code: "invalid_json", Message: "请求体不是合法 JSON"})
		return
	}
	result, apiErr := s.store.Writeback(req)
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Reset(); err != nil {
		writeAPIError(w, &inherit.APIError{Status: 500, Code: "reset_failed", Message: err.Error(), Retryable: true})
		return
	}
	writeJSON(w, http.StatusOK, s.store.LiveReport())
}

func (s *Server) handleScenarios(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"scenarios": inherit.ScenarioSummaries()})
}

func (s *Server) handleSample(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		name := strings.TrimSpace(r.URL.Query().Get("scenario"))
		if name == "" {
			writeJSON(w, http.StatusOK, inherit.SampleContractPayload())
			return
		}
		opts := sampleOptionsFromQuery(r)
		report, apiErr := inherit.BuildSampleReport(name, opts)
		if apiErr != nil {
			writeAPIError(w, apiErr)
			return
		}
		writeJSON(w, http.StatusOK, report)
		return
	}

	var body struct {
		Scenario string `json:"scenario"`
		inherit.SampleOptions
	}
	if err := decodeJSON(r, &body); err != nil {
		writeEnvelope(w, http.StatusBadRequest, nil, &inherit.APIError{Status: 400, Code: "invalid_json", Message: "请求体不是合法 JSON"})
		return
	}
	name := strings.TrimSpace(body.Scenario)
	if name == "" {
		name = strings.TrimSpace(r.URL.Query().Get("scenario"))
	}
	if name == "" {
		writeJSON(w, http.StatusOK, inherit.SampleContractPayload())
		return
	}
	opts := body.SampleOptions
	if q := r.URL.Query().Get("simulate_migration"); q == "true" || q == "1" {
		opts.SimulateMigration = true
	}
	report, apiErr := inherit.BuildSampleReport(name, opts)
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func sampleOptionsFromQuery(r *http.Request) inherit.SampleOptions {
	opts := inherit.SampleOptions{}
	q := r.URL.Query()
	if raw := q.Get("now"); raw != "" {
		if t, err := time.Parse(time.RFC3339, raw); err == nil {
			opts.Now = t
		}
	}
	if q.Get("simulate_migration") == "true" || q.Get("simulate_migration") == "1" {
		opts.SimulateMigration = true
	}
	if raw := q.Get("inject_failures"); raw != "" {
		for _, id := range strings.Split(raw, ",") {
			if id = strings.TrimSpace(id); id != "" {
				opts.InjectFailures = append(opts.InjectFailures, id)
			}
		}
	}
	return opts
}

func (s *Server) handleMigrationPlan(w http.ResponseWriter, r *http.Request) {
	_, state := s.store.Snapshot()
	_ = state
	writeJSON(w, http.StatusOK, s.store.MigrationPlan())
}

func (s *Server) handleMigrationRun(w http.ResponseWriter, r *http.Request) {
	var req inherit.MigrationRequest
	if err := decodeJSON(r, &req); err != nil {
		writeEnvelope(w, http.StatusBadRequest, nil, &inherit.APIError{Status: 400, Code: "invalid_json", Message: "请求体不是合法 JSON"})
		return
	}
	report, result, apiErr := s.store.RunMigration(req)
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	if !result.Committed {
		writeEnvelope(w, http.StatusUnprocessableEntity, report, &inherit.APIError{
			Status: 422, Code: "partial_failure", Message: result.Message, Retryable: true,
			Details: map[string]any{
				"committed": false, "rolled_back": true, "task_id": result.TaskID,
				"failed_count": result.FailedCount, "failed_items": result.FailedItems,
				"store_version": report.StoreVersion,
			},
		})
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleMigrationRetry(w http.ResponseWriter, r *http.Request) {
	var req inherit.MigrationRequest
	if err := decodeJSON(r, &req); err != nil {
		writeEnvelope(w, http.StatusBadRequest, nil, &inherit.APIError{Status: 400, Code: "invalid_json", Message: "请求体不是合法 JSON"})
		return
	}
	report, result, apiErr := s.store.RetryMigration(req, req.TaskID)
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	if !result.Committed {
		writeEnvelope(w, http.StatusUnprocessableEntity, report, &inherit.APIError{
			Status: 422, Code: "partial_failure", Message: result.Message, Retryable: true,
			Details: map[string]any{
				"committed": false, "rolled_back": true, "task_id": result.TaskID,
				"failed_count": result.FailedCount, "failed_items": result.FailedItems,
			},
		})
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleTasks(w http.ResponseWriter, r *http.Request) {
	_, state := s.store.Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{
		"store_version": state.StoreVersion,
		"tasks":         state.Tasks,
		"writebacks":    state.Writebacks,
		"history":       state.MigrationHistory,
	})
}

func (s *Server) handleI18nLanguages(w http.ResponseWriter, r *http.Request) {
	bundleFiles, _ := s.store.I18nLanguages()
	bundleSet := map[string]bool{}
	for _, code := range bundleFiles {
		bundleSet[code] = true
	}
	type langInfo struct {
		Code              string `json:"code"`
		Macro             string `json:"macro"`
		NativeName        string `json:"native_name"`
		EnglishName       string `json:"english_name"`
		Direction         string `json:"direction"`
		ResourceAvailable bool   `json:"resource_available"`
	}
	languages := make([]langInfo, 0, len(locale.Registry))
	for code, lang := range locale.Registry {
		languages = append(languages, langInfo{
			Code: code, Macro: lang.Macro, NativeName: lang.NativeName, EnglishName: lang.EnglishName,
			Direction: lang.Direction, ResourceAvailable: lang.Resource || bundleSet[code],
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"languages": languages, "bundle_files": bundleFiles})
}

func (s *Server) handleI18nBundle(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimSpace(r.URL.Query().Get("lang"))
	norm := locale.Normalize(raw)
	if !norm.Valid {
		writeAPIError(w, &inherit.APIError{Status: 400, Code: "invalid_language", Message: "无效的语言代码: " + raw,
			Retryable: false, Details: map[string]any{"reasons": norm.Reasons}})
		return
	}
	bundle, err := s.store.I18nBundle(norm.Canonical)
	if err != nil {
		writeAPIError(w, &inherit.APIError{Status: 404, Code: "resource_missing",
			Message: "本地缺少多语言资源包: " + norm.Canonical, Retryable: false,
			Details: map[string]any{"lang": norm.Canonical}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"lang": norm.Canonical, "direction": locale.Direction(norm.Canonical), "strings": bundle,
	})
}
