package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"fontfallback/internal/fallback"
	"fontfallback/internal/store"
)

const maxAnalyzeBody = 1 << 20

func (s *Server) handleAnalyze(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxAnalyzeBody)
	var req fallback.AnalyzeRequest
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_json", "请求体不是合法 JSON: "+err.Error())
		return
	}
	requestVersion, err := normalizeRequestVersion(req.RequestVersion)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "unsupported_request_version", err.Error())
		return
	}
	req.RequestVersion = requestVersion
	if req.ManifestVersion == "" {
		req.ManifestVersion = s.bundle.Manifest.ManifestVersion
	}
	if req.ClientRequestID == "" {
		req.ClientRequestID = "req-" + time.Now().UTC().Format("20060102T150405.000000000")
	}
	if req.DelayMS < 0 {
		req.DelayMS = 0
	}
	if req.DelayMS > 5000 {
		req.DelayMS = 5000
	}
	if req.DelayMS > 0 {
		timer := time.NewTimer(time.Duration(req.DelayMS) * time.Millisecond)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-r.Context().Done():
			writeAPIError(w, http.StatusRequestTimeout, "client_canceled", "迟到演练请求在服务端等待期间被取消")
			return
		}
	}

	data, err := s.analyzer.Analyze(req)
	if err != nil {
		status := http.StatusBadRequest
		code := "invalid_analysis_request"
		if strings.Contains(err.Error(), "unknown language") || strings.Contains(err.Error(), "unknown replacement") {
			code = "unknown_scope"
		}
		writeAPIError(w, status, code, err.Error())
		return
	}

	runID := store.NewRunID()
	proof, _, err := s.store.Save(runID, req.ClientRequestID, req.RequestVersion, req, data)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "persistence_failed", "结构化结果未能真实落盘: "+err.Error())
		return
	}
	data.Persistence = proof
	writeEnvelope(w, http.StatusOK, Envelope{
		Ok:              true,
		Service:         fallback.ServiceName,
		APIVersion:      fallback.APIVersion,
		RequestVersion:  req.RequestVersion,
		ResponseVersion: fallback.ResponseVersion,
		RequestID:       req.ClientRequestID,
		RunID:           runID,
		Data:            data,
		Persistence:     proof,
	})
}

func normalizeRequestVersion(version string) (string, error) {
	version = strings.TrimSpace(version)
	if version == "" || version == fallback.RequestVersion || version == "v1" || version == "font-fallback-request/v1" {
		return fallback.RequestVersion, nil
	}
	return "", errors.New("不支持的请求版本 " + version + "；当前支持 " + fallback.RequestVersion)
}
