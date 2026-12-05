// Package orientation implements the Screen Orientation Response Controller
// (屏幕方向响应控制器). It owns the controlled samples, the orientation
// classification rules shared with the local demo page, the append-only
// operation log with provenance reconstruction, and the batch/archive/
// confirmed-decision workflow.
package orientation

import "time"

// Direction is the coarse device orientation used for layout arrangement.
type Direction string

const (
	DirectionPortrait  Direction = "portrait"
	DirectionLandscape Direction = "landscape"
)

// Source identifies which signal produced the orientation decision.
type Source string

const (
	// SourceOrientationAPI means the Screen Orientation API was authoritative.
	SourceOrientationAPI Source = "orientation-api"
	// SourceSizeFallback means viewport size (resize / dimension candidate) was used.
	SourceSizeFallback Source = "size-fallback"
)

// FallbackReason explains why the size candidate was selected.
type FallbackReason string

const (
	ReasonAPIUnsupported FallbackReason = "api-unsupported"
	ReasonRotationLocked FallbackReason = "rotation-locked"
	ReasonSizeChange     FallbackReason = "size-change"
)

// LayoutMode is the arrangement applied to the local demo page regions.
type LayoutMode string

const (
	LayoutPortraitStack  LayoutMode = "portrait-stack"
	LayoutLandscapeSplit LayoutMode = "landscape-split"
)

// Viewport is the measured CSS pixel viewport.
type Viewport struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// OrientationState mirrors screen.orientation (type + angle).
type OrientationState struct {
	Type  string `json:"type"`
	Angle int    `json:"angle"`
}

// Observation is one orientation signal packet reported by the demo adapter
// or replayed from a controlled sample.
type Observation struct {
	// SampleID links the observation to a controlled source sample. It may be
	// empty for live device events.
	SampleID string `json:"sampleId,omitempty"`
	// APISupported reports whether the browser exposes the orientation API.
	APISupported bool `json:"apiSupported"`
	// Locked is the simulated/observed system rotation-lock flag.
	Locked bool `json:"locked"`
	// Orientation is the screen.orientation snapshot (zero value when absent).
	Orientation OrientationState `json:"orientation"`
	// Viewport is the current measured viewport.
	Viewport Viewport `json:"viewport"`
	// SizeChanged marks a resize/dimension candidate event.
	SizeChanged bool `json:"sizeChanged"`
	// Sequence is the monotonically increasing event sequence from the adapter.
	Sequence int64 `json:"sequence,omitempty"`
}

// ExpectedDecision is the oracle carried by each controlled sample.
type ExpectedDecision struct {
	Direction        Direction      `json:"direction"`
	Source           Source         `json:"source"`
	SourceReason     FallbackReason `json:"sourceReason"`
	LayoutMode       LayoutMode     `json:"layoutMode"`
	Arrangement      string         `json:"arrangement"`
	RemeasureTrigger string         `json:"remeasureTrigger"`
}

// Sample is a deterministic controlled scenario returned by the controller.
type Sample struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Scenario    string           `json:"scenario"`
	Summary     string           `json:"summary"`
	Tags        []string         `json:"tags"`
	Removable   bool             `json:"removable"`
	Observation Observation      `json:"observation"`
	Expected    ExpectedDecision `json:"expected"`
	// InputVersion is sha256:<hex> of the canonical observation input.
	InputVersion string `json:"inputVersion"`
}

// sampleFixture is the on-disk shared fact source (Go + Node tests).
type sampleFixture struct {
	SchemaVersion  string   `json:"schemaVersion"`
	Controller     string   `json:"controller"`
	ControllerName string   `json:"controllerName"`
	Description    string   `json:"description"`
	Samples        []Sample `json:"samples"`
}

// LayoutPlan describes how the three demo regions must be arranged.
type LayoutPlan struct {
	Mode        LayoutMode `json:"mode"`
	Arrangement string     `json:"arrangement"`
	Controls    string     `json:"controls"`
	Canvas      string     `json:"canvas"`
	Description string     `json:"description"`
	Remeasure   bool       `json:"remeasure"`
	Trigger     string     `json:"remeasureTrigger"`
}

// Decision is the classified orientation response.
type Decision struct {
	Direction    Direction      `json:"direction"`
	Source       Source         `json:"source"`
	SourceReason FallbackReason `json:"sourceReason,omitempty"`
	SourceLabel  string         `json:"sourceLabel"`
	Basis        string         `json:"basis"`
	Layout       LayoutPlan     `json:"layout"`
}

// Response is the controller's screen orientation response record payload.
type Response struct {
	RecordID     string `json:"recordId"`
	InputVersion string `json:"inputVersion"`
	Decision
	Observation Observation `json:"observation"`
	GeneratedAt time.Time   `json:"generatedAt"`
}

// FieldError is a validated input error with a stable code location.
type FieldError struct {
	Code     string `json:"code"`
	Field    string `json:"field"`
	Stage    string `json:"stage"`
	Message  string `json:"message"`
	Location string `json:"location"`
}

func (e *FieldError) Error() string {
	return e.Code + ": " + e.Field + " - " + e.Message + " (" + e.Location + ")"
}

// LogEntry is one append-only operation log record.
type LogEntry struct {
	ID            string         `json:"id"`
	Seq           int64          `json:"seq"`
	Timestamp     time.Time      `json:"timestamp"`
	Action        string         `json:"action"`
	RecordID      string         `json:"recordId,omitempty"`
	SampleID      string         `json:"sampleId,omitempty"`
	SampleName    string         `json:"sampleName,omitempty"`
	InputVersion  string         `json:"inputVersion,omitempty"`
	Status        string         `json:"status"`
	ErrorCode     string         `json:"errorCode,omitempty"`
	ErrorMessage  string         `json:"errorMessage,omitempty"`
	ErrorStage    string         `json:"errorStage,omitempty"`
	ErrorField    string         `json:"errorField,omitempty"`
	ErrorLocation string         `json:"errorLocation,omitempty"`
	Detail        map[string]any `json:"detail,omitempty"`
}

// Reconstruction is the provenance restore result after a source object is gone.
type Reconstruction struct {
	RecordID       string     `json:"recordId"`
	Found          bool       `json:"found"`
	InputVersion   string     `json:"inputVersion,omitempty"`
	SourceSampleID string     `json:"sourceSampleId,omitempty"`
	SourceName     string     `json:"sourceName,omitempty"`
	SourceExists   bool       `json:"sourceExists"`
	ErrorCode      string     `json:"errorCode,omitempty"`
	ErrorMessage   string     `json:"errorMessage,omitempty"`
	ErrorStage     string     `json:"errorStage,omitempty"`
	ErrorField     string     `json:"errorField,omitempty"`
	ErrorLocation  string     `json:"errorLocation,omitempty"`
	LogIDs         []string   `json:"logIds"`
	Entries        []LogEntry `json:"entries"`
	RestoredAt     time.Time  `json:"restoredAt"`
}
