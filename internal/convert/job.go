// Job management: a conversion is planned first (loss report attached), and
// the target file is only written after explicit confirmation. Cancelling a
// job leaves no partial output behind.
package convert

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"i18nconv/internal/checkpoint"
	"i18nconv/internal/formats"
)

// Job is a planned, not-yet-exported conversion.
type Job struct {
	ID           string     `json:"id"`
	SourceFormat string     `json:"source_format"`
	TargetFormat string     `json:"target_format"`
	SourceName   string     `json:"source_name"`
	OutputPath   string     `json:"output_path"`
	Loss         LossReport `json:"loss"`
	CreatedAt    time.Time  `json:"created_at"`
	output       []byte     // serialized target content, held until confirmed
}

// Manager tracks pending jobs and idempotency keys.
type Manager struct {
	mu          sync.Mutex
	jobs        map[string]*Job
	idempotency map[string]string // key -> job ID
	checkpoints *checkpoint.Store
}

// NewManager creates a Manager. checkpoints may be nil to disable
// checkpoint recording.
func NewManager(checkpoints *checkpoint.Store) *Manager {
	return &Manager{
		jobs:        map[string]*Job{},
		idempotency: map[string]string{},
		checkpoints: checkpoints,
	}
}

// ErrExists is returned when the output path already exists; existing files
// are never overwritten.
var ErrExists = errors.New("output file already exists")

// ErrUnknownJob is returned for confirm/cancel of an unknown job ID.
var ErrUnknownJob = errors.New("unknown or expired job")

// PlanRequest describes a conversion to plan.
type PlanRequest struct {
	SourceFormat   string
	TargetFormat   string
	SourceName     string // logical name of the input (for checkpoints)
	Content        []byte // source file content
	OutputPath     string
	IdempotencyKey string // optional; retries with the same key reuse the job
}

// Plan parses the source, builds the loss report from the capability matrix,
// serializes the target content in memory, and returns a pending job. Nothing
// is written to disk. Repeated calls with the same idempotency key return the
// existing job, so delayed client retries are safe.
func (m *Manager) Plan(req PlanRequest) (*Job, bool, error) {
	if !formats.Valid(req.SourceFormat) || !formats.Valid(req.TargetFormat) {
		return nil, false, fmt.Errorf("unsupported format pair %q -> %q", req.SourceFormat, req.TargetFormat)
	}
	m.mu.Lock()
	if req.IdempotencyKey != "" {
		if id, ok := m.idempotency[req.IdempotencyKey]; ok {
			if job, ok := m.jobs[id]; ok {
				m.mu.Unlock()
				return job, false, nil
			}
		}
	}
	m.mu.Unlock()
	res, err := formats.Parse(req.SourceFormat, req.Content)
	if err != nil {
		return nil, false, err
	}
	loss := PlanLoss(res, req.TargetFormat)
	out, err := formats.Serialize(req.TargetFormat, res)
	if err != nil {
		return nil, false, err
	}
	job := &Job{
		ID:           newID(),
		SourceFormat: req.SourceFormat,
		TargetFormat: req.TargetFormat,
		SourceName:   req.SourceName,
		OutputPath:   req.OutputPath,
		Loss:         loss,
		CreatedAt:    time.Now().UTC(),
		output:       out,
	}
	m.mu.Lock()
	m.jobs[job.ID] = job
	if req.IdempotencyKey != "" {
		m.idempotency[req.IdempotencyKey] = job.ID
	}
	m.mu.Unlock()
	return job, true, nil
}

// Get returns a pending job.
func (m *Manager) Get(id string) (*Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[id]
	if !ok {
		return nil, ErrUnknownJob
	}
	return job, nil
}

// Confirm writes the planned output to disk. The file is created exclusively:
// an existing file is never overwritten. On success the job is consumed and a
// checkpoint is recorded.
func (m *Manager) Confirm(id string, inputContent []byte) (string, error) {
	m.mu.Lock()
	job, ok := m.jobs[id]
	if ok {
		delete(m.jobs, id)
		for k, v := range m.idempotency {
			if v == id {
				delete(m.idempotency, k)
			}
		}
	}
	m.mu.Unlock()
	if !ok {
		return "", ErrUnknownJob
	}
	if err := os.MkdirAll(filepath.Dir(job.OutputPath), 0o755); err != nil {
		return "", err
	}
	f, err := os.OpenFile(job.OutputPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, os.ErrExist) {
		return "", fmt.Errorf("%w: %s", ErrExists, job.OutputPath)
	}
	if err != nil {
		return "", err
	}
	if _, err := f.Write(job.output); err != nil {
		f.Close()
		os.Remove(job.OutputPath) // never leave a partial file
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(job.OutputPath)
		return "", err
	}
	if m.checkpoints != nil {
		action := fmt.Sprintf("convert:%s->%s", job.SourceFormat, job.TargetFormat)
		_ = m.checkpoints.Record(checkpoint.Checkpoint{
			Action:     action,
			InputPath:  job.SourceName,
			InputHash:  checkpoint.HashContent(inputContent),
			OutputPath: job.OutputPath,
			OutputHash: checkpoint.HashContent(job.output),
		})
	}
	return job.OutputPath, nil
}

// Cancel discards a pending job. No output is ever written for a cancelled
// job, so cancelling never leaves partial files behind.
func (m *Manager) Cancel(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.jobs[id]; !ok {
		return ErrUnknownJob
	}
	delete(m.jobs, id)
	for k, v := range m.idempotency {
		if v == id {
			delete(m.idempotency, k)
		}
	}
	return nil
}

// RoundTripContent parses content and runs a round-trip verification through
// targetFormat, locating any lost fields.
func RoundTripContent(sourceFormat, targetFormat string, content []byte) (*RoundTripReport, error) {
	res, err := formats.Parse(sourceFormat, content)
	if err != nil {
		return nil, err
	}
	return RoundTrip(res, targetFormat)
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
