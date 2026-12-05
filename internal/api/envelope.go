package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// SchemaVersion bumps when the HTTP envelope shape changes.
const SchemaVersion = 1

var requestCounter uint64

// Envelope is the stable HTTP response shape used by every endpoint.
type Envelope struct {
	OK            bool       `json:"ok"`
	SchemaVersion int        `json:"schemaVersion"`
	RequestID     string     `json:"requestId"`
	ServedBy      string     `json:"servedBy"`
	Data          any        `json:"data,omitempty"`
	Error         *ErrorBody `json:"error,omitempty"`
}

// ErrorBody is the structured failure response returned by the Go service.
type ErrorBody struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Version   string `json:"version,omitempty"`
	Fault     string `json:"fault,omitempty"`
	Retryable bool   `json:"retryable"`
}

func newRequestID() string {
	n := atomic.AddUint64(&requestCounter, 1)
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return "req-" + strconv.FormatInt(time.Now().UnixNano(), 16) + "-" + hex.EncodeToString(b) + "-" + strconv.FormatUint(n, 10)
}

func writeJSON(w http.ResponseWriter, status int, env Envelope) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(env)
}

func writeData(w http.ResponseWriter, status int, data any) {
	writeJSON(w, status, Envelope{
		OK: true, SchemaVersion: SchemaVersion, RequestID: newRequestID(),
		ServedBy: "go-language-negotiation", Data: data,
	})
}

func writeAPIError(w http.ResponseWriter, status int, code, message string, version string, retryable bool) {
	writeJSON(w, status, Envelope{
		OK: false, SchemaVersion: SchemaVersion, RequestID: newRequestID(),
		ServedBy: "go-language-negotiation",
		Error:    &ErrorBody{Code: code, Message: message, Version: version, Retryable: retryable},
	})
}

// faultSpec maps the simulator's fault-injection tokens to HTTP failures.
type faultSpec struct {
	Status    int
	Code      string
	Message   string
	Retryable bool
}

func faultSpecFor(fault string) (faultSpec, bool) {
	switch strings.ToLower(strings.TrimSpace(fault)) {
	case "", "none", "off", "ok":
		return faultSpec{}, false
	case "500", "internal", "error":
		return faultSpec{500, "NEGOTIATE_INTERNAL_FAILURE", "Go 语言协商服务内部错误（故障注入 500），协商结果未生成", true}, true
	case "503", "unavailable", "down":
		return faultSpec{503, "NEGOTIATE_UNAVAILABLE", "Go 语言协商服务暂时不可用（故障注入 503），请稍后重试", true}, true
	case "504", "timeout":
		return faultSpec{504, "NEGOTIATE_TIMEOUT", "Go 语言协商服务响应超时（故障注入 504），后台刷新将重试", true}, true
	case "400", "bad_request":
		return faultSpec{400, "NEGOTIATE_BAD_REQUEST", "协商请求被服务拒绝（故障注入 400）", false}, true
	default:
		return faultSpec{400, "UNKNOWN_FAULT", "未知的故障模式: " + fault, false}, true
	}
}
