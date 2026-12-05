package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

func requestID() string {
	buffer := make([]byte, 7)
	if _, err := rand.Read(buffer); err != nil {
		return fmt.Sprintf("req-%d", time.Now().UnixNano())
	}
	return "req-" + hex.EncodeToString(buffer)
}

func (a *App) handleProxyDocuments(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	language := r.URL.Query().Get("lang")
	response := ProxyResponse{
		Status:     "ok",
		StatusCode: http.StatusOK,
		Message:    "模拟载荷已就绪，可直接渲染",
		Source:     "mock://documentation-catalog",
		RequestID:  requestID(),
		FetchedAt:  nowISO(),
		Cache:      "BYPASS",
		Renderable: true,
		Headers: map[string]string{
			"content-type":    "application/json; charset=utf-8",
			"x-proxy-source":  "go-request-proxy",
			"x-upstream-mode": "deterministic-mock",
			"x-cache":         "BYPASS",
		},
	}

	if r.URL.Query().Get("simulate") == "error" {
		response.Status = "degraded"
		response.StatusCode = http.StatusBadGateway
		response.Message = "上游模拟服务不可用，未返回可渲染载荷"
		response.Renderable = false
		response.Error = "upstream_mock_unavailable"
		response.LatencyMS = time.Since(started).Milliseconds() + 12
		writeJSON(w, response.StatusCode, response)
		return
	}

	payload := a.store.ProxyPayload(language)
	response.Payload = &payload
	response.LatencyMS = time.Since(started).Milliseconds() + 7
	writeJSON(w, response.StatusCode, response)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		http.Error(w, `{"status":"error","message":"response encoding failed"}`, http.StatusInternalServerError)
	}
}

func writeAPIError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"status":  "error",
		"code":    code,
		"message": message,
	})
}
