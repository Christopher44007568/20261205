package formerr

import (
	"sync"
)

// BatchRecord is one record of the multilingual error-presentation batch.
// ID is the stable record identity and acts as the idempotency key.
type BatchRecord struct {
	ID     string      `json:"id"`
	Locale string      `json:"locale"`
	Error  ErrorRecord `json:"error"`
}

// ItemOutput is the presented result for one batch record.
type ItemOutput struct {
	ID           string        `json:"id"`
	Locale       string        `json:"locale"`
	View         *ViewError    `json:"view,omitempty"`
	Presentation *Presentation `json:"presentation,omitempty"`
}

// ItemResult is the per-record outcome. Successful and failed items are always
// reported in separate slices of BatchReport.
type ItemResult struct {
	ID       string      `json:"id"`
	OK       bool        `json:"ok"`
	Output   *ItemOutput `json:"output,omitempty"`
	Err      string      `json:"error,omitempty"`
	Attempts int         `json:"attempts"`
	Replayed bool        `json:"replayed,omitempty"`
}

// BatchReport partitions every processed record into Succeeded and Failed.
type BatchReport struct {
	Total     int          `json:"total"`
	Succeeded []ItemResult `json:"succeeded"`
	Failed    []ItemResult `json:"failed"`
	Executed  []string     `json:"executedThisRun"`
	Replayed  []string     `json:"replayedThisRun"`
}

// Ledger remembers completed records and execution counts so retries never
// re-execute successful items.
type Ledger struct {
	mu         sync.Mutex
	successes  map[string]ItemResult
	failures   map[string]string
	executions map[string]int
	attempts   map[string]int
}

// NewLedger creates an empty batch ledger.
func NewLedger() *Ledger {
	return &Ledger{
		successes:  make(map[string]ItemResult),
		failures:   make(map[string]string),
		executions: make(map[string]int),
		attempts:   make(map[string]int),
	}
}

// ExecutionCount returns how many times the worker actually ran for an ID.
func (l *Ledger) ExecutionCount(id string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.executions[id]
}

// AttemptCount returns the number of processing attempts for an ID.
func (l *Ledger) AttemptCount(id string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.attempts[id]
}

// SucceededIDs returns the IDs that completed successfully.
func (l *Ledger) SucceededIDs() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	ids := make([]string, 0, len(l.successes))
	for id := range l.successes {
		ids = append(ids, id)
	}
	return ids
}

func (l *Ledger) success(id string) (ItemResult, bool) {
	result, ok := l.successes[id]
	return result, ok
}

func (l *Ledger) hasFailure(id string) bool {
	_, ok := l.failures[id]
	return ok
}

func (l *Ledger) beginAttempt(id string) int {
	l.attempts[id]++
	l.executions[id]++
	return l.attempts[id]
}

func (l *Ledger) storeSuccess(result ItemResult) {
	l.successes[result.ID] = result
	delete(l.failures, result.ID)
}

func (l *Ledger) storeFailure(id, message string) {
	l.failures[id] = message
	delete(l.successes, id)
}

// Worker processes one batch record. Production wiring uses the presenter;
// tests inject scripted workers to simulate transient exception branches.
type Worker func(record BatchRecord) (*ItemOutput, error)

// BatchProcessor runs batch records with a ledger-backed retry policy.
type BatchProcessor struct {
	presenter *Presenter
	ledger    *Ledger
	worker    Worker
}

// NewBatchProcessor creates a processor. If ledger is nil a fresh one is used.
func NewBatchProcessor(presenter *Presenter, ledger *Ledger) *BatchProcessor {
	if ledger == nil {
		ledger = NewLedger()
	}
	return &BatchProcessor{presenter: presenter, ledger: ledger}
}

// WithWorker injects a custom worker (test stubs / alternate pipelines).
func (b *BatchProcessor) WithWorker(worker Worker) *BatchProcessor {
	b.worker = worker
	return b
}

// Ledger exposes the underlying ledger for assertions.
func (b *BatchProcessor) Ledger() *Ledger { return b.ledger }

// Process runs all records. Already-successful IDs are replayed from the
// ledger without invoking the worker; failed or new IDs are executed. The
// returned report keeps successes and failures in separate slices.
func (b *BatchProcessor) Process(records []BatchRecord) *BatchReport {
	report := &BatchReport{
		Total:     len(records),
		Succeeded: make([]ItemResult, 0),
		Failed:    make([]ItemResult, 0),
		Executed:  make([]string, 0),
		Replayed:  make([]string, 0),
	}
	for _, record := range records {
		if cached, ok := b.ledger.success(record.ID); ok {
			cached.Replayed = true
			report.Succeeded = append(report.Succeeded, cached)
			report.Replayed = append(report.Replayed, record.ID)
			continue
		}
		result := b.execute(record)
		if result.OK {
			report.Succeeded = append(report.Succeeded, result)
		} else {
			report.Failed = append(report.Failed, result)
		}
		report.Executed = append(report.Executed, record.ID)
	}
	return report
}

// RetryFailed reprocesses only records whose last outcome was a failure.
// Successful records are never re-executed.
func (b *BatchProcessor) RetryFailed(records []BatchRecord) *BatchReport {
	report := &BatchReport{
		Total:     0,
		Succeeded: make([]ItemResult, 0),
		Failed:    make([]ItemResult, 0),
		Executed:  make([]string, 0),
		Replayed:  make([]string, 0),
	}
	for _, record := range records {
		if !b.ledger.hasFailure(record.ID) {
			continue
		}
		report.Total++
		result := b.execute(record)
		if result.OK {
			report.Succeeded = append(report.Succeeded, result)
		} else {
			report.Failed = append(report.Failed, result)
		}
		report.Executed = append(report.Executed, record.ID)
	}
	return report
}

func (b *BatchProcessor) execute(record BatchRecord) ItemResult {
	attempts := b.ledger.beginAttempt(record.ID)
	worker := b.worker
	if worker == nil {
		worker = b.defaultWorker
	}
	output, err := worker(record)
	if err != nil {
		message := err.Error()
		b.ledger.storeFailure(record.ID, message)
		return ItemResult{ID: record.ID, OK: false, Err: message, Attempts: attempts}
	}
	result := ItemResult{ID: record.ID, OK: true, Output: output, Attempts: attempts}
	b.ledger.storeSuccess(result)
	return result
}

// defaultWorker presents a single error record. Invalid records (empty field
// or code) are failures; unknown codes are not failures because the presenter
// produces a diagnosable fallback.
func (b *BatchProcessor) defaultWorker(record BatchRecord) (*ItemOutput, error) {
	if record.ID == "" {
		return nil, ErrBatchMissingID
	}
	if record.Error.Field == "" {
		return nil, ErrBatchMissingField
	}
	if record.Error.Code == "" {
		return nil, ErrBatchMissingCode
	}
	presentation, err := b.presenter.Render(record.Locale, []ErrorRecord{record.Error})
	if err != nil {
		return nil, err
	}
	output := &ItemOutput{ID: record.ID, Locale: presentation.Locale, Presentation: presentation}
	if len(presentation.Fields) > 0 && len(presentation.Fields[0].Errors) > 0 {
		view := presentation.Fields[0].Errors[0]
		output.View = &view
	}
	return output, nil
}

// PartitionIDs returns the IDs in each report bucket; useful for assertions.
func (r *BatchReport) PartitionIDs() (succeeded []string, failed []string) {
	for _, item := range r.Succeeded {
		succeeded = append(succeeded, item.ID)
	}
	for _, item := range r.Failed {
		failed = append(failed, item.ID)
	}
	return succeeded, failed
}
