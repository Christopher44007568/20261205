package server

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
)

// Identity 表示一次请求的调用身份。本地测试 API 必须在延迟响应
// 之后仍然保留原请求身份，并原样回显给调用方。
type Identity struct {
	RequestID   string `json:"requestId"`
	OwnerID     string `json:"ownerId"`
	ExecutionID string `json:"executionId"`
}

const (
	HeaderRequestID   = "X-Request-Id"
	HeaderOwnerID     = "X-Owner-Id"
	HeaderExecutionID = "X-Execution-Id"
	HeaderTestDelay   = "X-Test-Delay"
)

func newID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// identityFrom 从请求头提取身份；缺少 RequestID 时由服务端补发，
// 保证每个响应都能携带稳定身份。
func identityFrom(r *http.Request) Identity {
	id := Identity{
		RequestID:   r.Header.Get(HeaderRequestID),
		OwnerID:     r.Header.Get(HeaderOwnerID),
		ExecutionID: r.Header.Get(HeaderExecutionID),
	}
	if id.RequestID == "" {
		id.RequestID = newID()
	}
	return id
}

// applyTo 把身份写回响应头，调用方可校验身份未被延迟或代理篡改。
func (id Identity) applyTo(w http.ResponseWriter) {
	w.Header().Set(HeaderRequestID, id.RequestID)
	if id.OwnerID != "" {
		w.Header().Set(HeaderOwnerID, id.OwnerID)
	}
	if id.ExecutionID != "" {
		w.Header().Set(HeaderExecutionID, id.ExecutionID)
	}
}
