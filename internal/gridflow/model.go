// Package gridflow implements the "Grid 区域流程" request proxy used by the
// CSS Grid area editor. The browser only talks to this Go proxy; the proxy
// forwards round requests to an upstream layout-data provider and returns a
// stable JSON envelope. Failure responses are first-class and always carry
// the metadata needed to correlate the request (flow id, request id, round,
// failure mode, timestamp, retryability).
package gridflow

import "time"

const (
	// Schema is the envelope schema identifier advertised on every response.
	Schema = "grid-area-flow/v1"
	// FlowID is the stable identifier of the Grid 区域流程.
	FlowID = "grid-region-flow"

	ModeNone        = "none"
	ModeProxy500    = "proxy-500"
	ModeBadGateway  = "bad-gateway"
	ModeUnavailable = "unavailable"
	ModeConflict    = "conflict"
	ModeTimeout     = "timeout"
)

// Track is one grid track (column or row).
type Track struct {
	ID    string  `json:"id"`
	Value float64 `json:"value"`
	Unit  string  `json:"unit"` // px | fr
	Min   float64 `json:"min"`
	Max   float64 `json:"max,omitempty"`
}

// Area is a named grid region expressed with 1-based CSS grid lines.
type Area struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Label     string  `json:"label"`
	Tone      string  `json:"tone,omitempty"`
	ColStart  int     `json:"colStart"`
	ColEnd    int     `json:"colEnd"`
	RowStart  int     `json:"rowStart"`
	RowEnd    int     `json:"rowEnd"`
	MinWidth  float64 `json:"minWidth"`
	MinHeight float64 `json:"minHeight"`
}

// Layout is the editable grid configuration.
type Layout struct {
	Gap     float64 `json:"gap"`
	Columns []Track `json:"columns"`
	Rows    []Track `json:"rows"`
	Areas   []Area  `json:"areas"`
}

// Round is one deterministic data round entering the Grid region.
type Round struct {
	Round  int    `json:"round"`
	ID     string `json:"id"`
	Title  string `json:"title"`
	Note   string `json:"note,omitempty"`
	Layout Layout `json:"layout"`
}

// Meta is the correlation metadata retained on every envelope, including
// failure envelopes.
type Meta struct {
	FlowID      string `json:"flowId"`
	RequestID   string `json:"requestId"`
	Round       int    `json:"round,omitempty"`
	Mode        string `json:"mode,omitempty"`
	Upstream    string `json:"upstream,omitempty"`
	Attempt     int    `json:"attempt,omitempty"`
	GeneratedAt string `json:"generatedAt"`
	ReceivedAt  string `json:"receivedAt,omitempty"`
	Retryable   bool   `json:"retryable,omitempty"`
}

// FailureBody is the structured error payload. The frontend never matches on
// Chinese text; it switches on Code and keeps Meta for diagnostics.
type FailureBody struct {
	Code      string         `json:"code"`
	Message   string         `json:"message"`
	Retryable bool           `json:"retryable"`
	Details   map[string]any `json:"details,omitempty"`
}

// Envelope is the single response shape for /api/grid-flow/*.
type Envelope struct {
	Status string       `json:"status"` // ok | error
	Schema string       `json:"schema"`
	Meta   Meta         `json:"meta"`
	Round  *Round       `json:"round,omitempty"`
	Rounds []Round      `json:"rounds,omitempty"`
	Error  *FailureBody `json:"error,omitempty"`
}

// StateResponse describes the proxy/flow state for the diagnostics panel.
type StateResponse struct {
	Status       string      `json:"status"`
	Schema       string      `json:"schema"`
	FlowID       string      `json:"flowId"`
	FailureMode  string      `json:"failureMode"`
	RequestCount int64       `json:"requestCount"`
	RoundCount   int         `json:"roundCount"`
	Rounds       []RoundInfo `json:"rounds"`
	ServerTime   string      `json:"serverTime"`
}

// RoundInfo is the lightweight round summary listed by the state endpoint.
type RoundInfo struct {
	Round int    `json:"round"`
	ID    string `json:"id"`
	Title string `json:"title"`
}

func nowUTC() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

// FailureModeSpec maps an injectable mode to HTTP status / stable code.
type FailureModeSpec struct {
	Mode       string
	HTTPStatus int
	Code       string
	Message    string
	Retryable  bool
}

func FailureModeSpecFor(mode string) (FailureModeSpec, bool) {
	specs := map[string]FailureModeSpec{
		ModeProxy500: {
			Mode: ModeProxy500, HTTPStatus: 500, Code: "GRID_FLOW_PROXY_ERROR",
			Message:   "Grid 区域流程代理内部错误：请求未能完成转发。",
			Retryable: true,
		},
		ModeBadGateway: {
			Mode: ModeBadGateway, HTTPStatus: 502, Code: "GRID_FLOW_UPSTREAM_BAD_GATEWAY",
			Message:   "Grid 区域流程上游数据源返回了无效响应（502 Bad Gateway）。",
			Retryable: true,
		},
		ModeUnavailable: {
			Mode: ModeUnavailable, HTTPStatus: 503, Code: "GRID_FLOW_UPSTREAM_UNAVAILABLE",
			Message:   "Grid 区域流程上游数据源暂时不可用（503 Service Unavailable）。",
			Retryable: true,
		},
		ModeConflict: {
			Mode: ModeConflict, HTTPStatus: 409, Code: "GRID_FLOW_ROUND_CONFLICT",
			Message:   "Grid 区域流程轮次冲突：请求的轮次与当前流程代际不一致（409 Conflict）。",
			Retryable: false,
		},
		ModeTimeout: {
			Mode: ModeTimeout, HTTPStatus: 504, Code: "GRID_FLOW_UPSTREAM_TIMEOUT",
			Message:   "Grid 区域流程上游响应超时（504 Gateway Timeout）。",
			Retryable: true,
		},
	}
	spec, ok := specs[mode]
	return spec, ok
}

func NormalizeFailureMode(mode string) string {
	switch mode {
	case "", "off":
		return ModeNone
	case "500", "internal", "proxy-error":
		return ModeProxy500
	case "502", "bad_gateway", "badgateway", "bad-gateway":
		return ModeBadGateway
	case "503", "unavailable", "service-unavailable":
		return ModeUnavailable
	case "409", "conflict":
		return ModeConflict
	case "504", "timeout", "gateway-timeout":
		return ModeTimeout
	default:
		return mode
	}
}
