// Package nrpa implements the versioned mock API for the
// "Nested Return Path Animator" (嵌套返回路径动画器).
//
// Every response carries an explicit response version so the browser
// visualizer and the Go mock can reconcile branch results end to end.
package nrpa

const (
	// ServiceName is the stable service identifier used in envelopes/headers.
	ServiceName = "nested-return-path-animator"
	// ServiceVersion is the released Go mock service version.
	ServiceVersion = "1.0.0"
	// APIVersion is the HTTP API contract version.
	APIVersion = "nrpa/v1"
	// ResponseVersion is the envelope/data contract version.
	// Bump only when the branch result shape changes.
	ResponseVersion = "nrpa-response/1"

	// Header names used for frontend/backend reconciliation.
	HeaderService        = "X-NRPA-Service"
	HeaderVersion        = "X-NRPA-Version"
	HeaderAPIVersion     = "X-NRPA-API-Version"
	HeaderResponseVer    = "X-NRPA-Response-Version"
	HeaderResponseSeq    = "X-NRPA-Response-Seq"
	HeaderRequestID      = "X-NRPA-Request-Id"
	)

// Branch statuses.
const (
	BranchPending   = "pending"
	BranchRunning   = "running"
	BranchSucceeded = "succeeded"
	BranchFailed    = "failed"
)

// Event kinds recorded by the return-path visualizer.
const (
	EventOpen   = "open"
	EventSwitch = "switch"
	EventClose  = "close"
	EventCancel = "cancel"
)

// Envelope is the unified response shape for every /api/nrpa endpoint.
type Envelope struct {
	OK             bool        `json:"ok"`
	Service        string      `json:"service"`
	Version        string      `json:"version"`
	APIVersion     string      `json:"apiVersion"`
	ResponseVersion string     `json:"responseVersion"`
	ResponseSeq    uint64      `json:"responseSeq"`
	RequestID      string      `json:"requestId"`
	Data           interface{} `json:"data,omitempty"`
	Error          *APIError   `json:"error,omitempty"`
}

// APIError is the explicit failure payload. Failures are never rendered as
// success by the client.
type APIError struct {
	Code    string                 `json:"code"`
	Message string                 `json:"message"`
	Details map[string]interface{} `json:"details,omitempty"`
}

func (e *APIError) Error() string { return e.Code + ": " + e.Message }

// VersionInfo is returned by GET /api/nrpa/version and embedded in health.
type VersionInfo struct {
	Service         string   `json:"service"`
	Animator        string   `json:"animator"`
	AnimatorVersion string   `json:"animatorVersion"`
	ServiceVersion  string   `json:"serviceVersion"`
	APIVersion      string   `json:"apiVersion"`
	ResponseVersion string   `json:"responseVersion"`
	EventKinds      []string `json:"eventKinds"`
	BranchStatuses  []string `json:"branchStatuses"`
}

// NewVersionInfo builds the canonical version descriptor.
func NewVersionInfo() VersionInfo {
	return VersionInfo{
		Service:         ServiceName,
		Animator:        "嵌套返回路径动画器",
		AnimatorVersion:  ServiceVersion,
		ServiceVersion:  ServiceVersion,
		APIVersion:      APIVersion,
		ResponseVersion: ResponseVersion,
		EventKinds:      []string{EventOpen, EventSwitch, EventClose, EventCancel},
		BranchStatuses:  []string{BranchPending, BranchRunning, BranchSucceeded, BranchFailed},
	}
}
