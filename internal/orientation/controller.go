package orientation

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

// NotFoundError signals that a referenced source object / record does not exist.
type NotFoundError struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("%s not found: %s", e.Kind, e.ID)
}

// NotFound builds a NotFoundError.
func NotFound(kind, id string) *NotFoundError {
	return &NotFoundError{Kind: kind, ID: id}
}

// IsNotFound reports whether err is a NotFoundError.
func IsNotFound(err error) bool {
	var nf *NotFoundError
	return errors.As(err, &nf)
}

// Controller is the "屏幕方向响应控制器" (Screen Orientation Response
// Controller). It owns the controlled sample catalog, current response
// records, archived result snapshots, immutable confirmed decisions and the
// append-only operation log. All state access is mutex-protected.
type Controller struct {
	mu sync.Mutex

	log *OperationLog

	samples     map[string]Sample
	sampleOrder []string

	records   map[string]*ResultRecord
	archive   []ArchiveEntry
	decisions map[string]*DecisionRecord

	batchSeq int64
}

// ScreenOrientationResponseController is the canonical domain name of the
// controller (屏幕方向响应控制器). It is a type alias so callers and tooling
// can reference the requirement's component name directly.
type ScreenOrientationResponseController = Controller

// NewScreenOrientationResponseController is the named constructor for the
// Screen Orientation Response Controller.
func NewScreenOrientationResponseController(dataDir string) (*ScreenOrientationResponseController, error) {
	return NewController(dataDir)
}

// NewController seeds the deterministic sample catalog and opens the log.
// An empty dataDir makes the log in-memory (used by unit tests).
func NewController(dataDir string) (*Controller, error) {
	opLog, err := NewOperationLog(dataDir)
	if err != nil {
		return nil, err
	}
	samples := MustLoadSamples()
	c := &Controller{
		log:       opLog,
		samples:   make(map[string]Sample, len(samples)),
		records:   make(map[string]*ResultRecord),
		decisions: make(map[string]*DecisionRecord),
	}
	for _, s := range samples {
		c.samples[s.ID] = s
		c.sampleOrder = append(c.sampleOrder, s.ID)
	}
	c.log.Append(LogEntry{
		Action: "controller.seed",
		Status: "ok",
		Detail: map[string]any{
			"controller": "screen-orientation-response-controller",
			"name":       "屏幕方向响应控制器",
			"samples":    len(samples),
		},
	})
	return c, nil
}

// Close releases persisted resources.
func (c *Controller) Close() error { return c.log.Close() }

// Log exposes the operation log for read-only handlers/tests.
func (c *Controller) Log() *OperationLog { return c.log }

// ListSamples returns the controlled catalog in stable order.
func (c *Controller) ListSamples() []Sample {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Sample, 0, len(c.sampleOrder))
	for _, id := range c.sampleOrder {
		out = append(out, c.samples[id])
	}
	return out
}

// GetSample returns one controlled source sample.
func (c *Controller) GetSample(id string) (Sample, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.samples[id]
	if !ok {
		return Sample{}, NotFound("sample", id)
	}
	return s, nil
}

// SampleExists reports whether a source object is still present.
func (c *Controller) SampleExists(id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.samples[id]
	return ok
}

// sampleNameLocked resolves a sample display name for log provenance. Callers
// must hold c.mu.
func (c *Controller) sampleNameLocked(id string) string {
	if id == "" {
		return ""
	}
	if s, ok := c.samples[id]; ok {
		return s.Name
	}
	return ""
}

// RemoveSample deletes a source object from the active catalog. The removal is
// written to the operation log together with the input version; prior response
// log entries keep their own input version / error location, so provenance can
// still be reconstructed afterwards.
func (c *Controller) RemoveSample(id string) (LogEntry, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.samples[id]
	if !ok {
		return LogEntry{}, NotFound("sample", id)
	}
	delete(c.samples, id)
	for i, orderedID := range c.sampleOrder {
		if orderedID == id {
			c.sampleOrder = append(c.sampleOrder[:i], c.sampleOrder[i+1:]...)
			break
		}
	}
	entry := c.log.Append(LogEntry{
		Action:       "sample.remove",
		SampleID:     id,
		SampleName:   s.Name,
		InputVersion: InputVersionOf(map[string]string{"sampleId": id, "action": "remove"}),
		Status:       "ok",
		Detail: map[string]any{
			"removable": s.Removable,
			"scenario":  s.Scenario,
		},
	})
	return entry, nil
}

// EvaluateRequest is the single screen-orientation-response input envelope.
type EvaluateRequest struct {
	RecordID    string      `json:"recordId"`
	Observation Observation `json:"observation"`
}

// EvaluateResult wraps the response with the audit log id.
type EvaluateResult struct {
	Response Response `json:"response"`
	LogID    string   `json:"logId"`
}

// Evaluate validates one observation, classifies the orientation and records
// an auditable response. Invalid input produces a FieldError carrying the
// exact error location; the failed attempt is still logged with its input
// version so it can be reconstructed after source removal.
func (c *Controller) Evaluate(req EvaluateRequest) (*EvaluateResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	recordID := req.RecordID
	if recordID == "" {
		recordID = fmt.Sprintf("rec-%d", time.Now().UnixNano())
	}
	inputVersion := InputVersionOf(req.Observation)
	sampleID := req.Observation.SampleID
	sampleName := c.sampleNameLocked(sampleID)

	if err := ValidateObservation(req.Observation); err != nil {
		fe, ok := err.(*FieldError)
		if !ok {
			fe = NewFieldError("validate-observation", "observation", "INVALID_OBSERVATION", err.Error())
		}
		c.log.Append(LogEntry{
			Action:        "response.evaluate",
			RecordID:      recordID,
			SampleID:      sampleID,
			SampleName:    sampleName,
			InputVersion:  inputVersion,
			Status:        "error",
			ErrorCode:     fe.Code,
			ErrorMessage:  fe.Message,
			ErrorStage:    fe.Stage,
			ErrorField:    fe.Field,
			ErrorLocation: fe.Location,
		})
		return nil, fe
	}

	decision := Classify(req.Observation)
	resp := Response{
		RecordID:     recordID,
		InputVersion: inputVersion,
		Decision:     decision,
		Observation:  req.Observation,
		GeneratedAt:  time.Now().UTC(),
	}
	entry := c.log.Append(LogEntry{
		Action:       "response.evaluate",
		RecordID:     recordID,
		SampleID:     sampleID,
		SampleName:   sampleName,
		InputVersion: inputVersion,
		Status:       "ok",
		Detail: map[string]any{
			"direction":    string(decision.Direction),
			"source":       string(decision.Source),
			"sourceReason": string(decision.SourceReason),
			"layoutMode":   string(decision.Layout.Mode),
		},
	})
	return &EvaluateResult{Response: resp, LogID: entry.ID}, nil
}
