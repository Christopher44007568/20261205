package nrpa

import (
	"sync"
)

// BranchSpec is the client-provided description of one animation branch.
type BranchSpec struct {
	ID      string `json:"id"`
	Label   string `json:"label,omitempty"`
	Kind    string `json:"kind,omitempty"`
	DelayMS int    `json:"delayMs,omitempty"`
	Fail    bool   `json:"fail,omitempty"`
}

// BranchRecord is the server-side ledger entry for one branch result.
type BranchRecord struct {
	ID              string     `json:"id"`
	Label           string     `json:"label"`
	Kind            string     `json:"kind"`
	Status          string     `json:"status"`
	Attempts        int        `json:"attempts"`
	DelayMS         int        `json:"delayMs"`
	ForcedFail      bool       `json:"forcedFail"`
	ResponseVersion string     `json:"responseVersion"`
	ResponseSeq     uint64     `json:"responseSeq"`
	ErrorCode       string     `json:"errorCode,omitempty"`
	ErrorMessage    string     `json:"errorMessage,omitempty"`
	ErrorDetails    map[string]any `json:"errorDetails,omitempty"`
}

// BranchResult is the per-resolve response data.
type BranchResult struct {
	BatchID string        `json:"batchId"`
	Branch  BranchRecord  `json:"branch"`
	Batch   *BatchSnapshot `json:"batch"`
}

// BatchSnapshot is a JSON-safe view of a batch ledger.
type BatchSnapshot struct {
	ID        string         `json:"id"`
	Epoch     int            `json:"epoch"`
	Trigger   string         `json:"trigger,omitempty"`
	CreatedSeq uint64        `json:"createdSeq"`
	Branches  []BranchRecord `json:"branches"`
	Succeeded []string       `json:"succeededIds"`
	Failed    []string       `json:"failedIds"`
	Pending   []string       `json:"pendingIds"`
}

type batch struct {
	id         string
	epoch      int
	trigger    string
	createdSeq uint64
	order      []string
	branches   map[string]*BranchRecord
}

// Ledger keeps all batches in memory. Each branch settles independently so
// late results are never collapsed or overwritten by newer operations.
type Ledger struct {
	mu       sync.Mutex
	seq      uint64
	batches  map[string]*batch
	order    []string
}

// NewLedger creates an empty ledger.
func NewLedger() *Ledger {
	return &Ledger{batches: map[string]*batch{}}
}

// nextSeq must be called with mu held.
func (l *Ledger) nextSeq() uint64 {
	l.seq++
	return l.seq
}

// CreateBatch records a batch with its planned branches (all pending).
// Re-creating the same batch id replaces the plan only if no branch has
// settled yet; settled ledgers are immutable history.
func (l *Ledger) CreateBatch(id string, epoch int, trigger string, specs []BranchSpec) BatchSnapshot {
	l.mu.Lock()
	defer l.mu.Unlock()

	if existing, ok := l.batches[id]; ok && !l.batchSettledLocked(existing) {
		existing.epoch = epoch
		existing.trigger = trigger
		existing.order = nil
		existing.branches = map[string]*BranchRecord{}
		for _, spec := range specs {
			l.addBranchLocked(existing, spec)
		}
		return l.snapshotLocked(existing)
	}
	if existing, ok := l.batches[id]; ok {
		// Settled ledgers are immutable history: repeated create calls are
		// idempotent and must not wipe preserved success/failure items.
		return l.snapshotLocked(existing)
	}

	b := &batch{
		id:         id,
		epoch:      epoch,
		trigger:    trigger,
		createdSeq: l.nextSeq(),
		branches:   map[string]*BranchRecord{},
	}
	for _, spec := range specs {
		l.addBranchLocked(b, spec)
	}
	l.batches[id] = b
	l.order = append(l.order, id)
	return l.snapshotLocked(b)
}

func (l *Ledger) addBranchLocked(b *batch, spec BranchSpec) {
	if spec.ID == "" {
		spec.ID = "branch-" + itoa(len(b.order)+1)
	}
	label := spec.Label
	if label == "" {
		label = spec.ID
	}
	kind := spec.Kind
	if kind == "" {
		kind = "path-animation"
	}
	b.branches[spec.ID] = &BranchRecord{
		ID:         spec.ID,
		Label:      label,
		Kind:       kind,
		Status:     BranchPending,
		DelayMS:    spec.DelayMS,
		ForcedFail: spec.Fail,
	}
	b.order = append(b.order, spec.ID)
}

func (l *Ledger) batchSettledLocked(b *batch) bool {
	for _, id := range b.order {
		switch b.branches[id].Status {
		case BranchSucceeded, BranchFailed:
			return true
		}
	}
	return false
}

// ResolveBranch applies one branch outcome. The caller is responsible for
// any simulated delay before calling. A missing batch is auto-created so
// late/retried results never get lost.
func (l *Ledger) ResolveBranch(batchID, branchID string, fail bool, delayMS int, errCode, errMsg string, details map[string]any) (BranchRecord, BatchSnapshot, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	b, ok := l.batches[batchID]
	if !ok {
		b = &batch{id: batchID, createdSeq: l.nextSeq(), branches: map[string]*BranchRecord{}}
		l.batches[batchID] = b
		l.order = append(l.order, batchID)
	}

	rec, exists := b.branches[branchID]
	if !exists {
		rec = &BranchRecord{ID: branchID, Label: branchID, Kind: "path-animation"}
		b.branches[branchID] = rec
		b.order = append(b.order, branchID)
	}

	rec.Attempts++
	rec.DelayMS = delayMS
	rec.ForcedFail = fail
	rec.ResponseVersion = ResponseVersion
	rec.ResponseSeq = l.nextSeq()

	if fail {
		rec.Status = BranchFailed
		if errCode == "" {
			errCode = "nrpa_branch_failed"
		}
		if errMsg == "" {
			errMsg = "动画分支执行失败（mock 故障注入）"
		}
		rec.ErrorCode = errCode
		rec.ErrorMessage = errMsg
		rec.ErrorDetails = details
	} else {
		rec.Status = BranchSucceeded
		rec.ErrorCode = ""
		rec.ErrorMessage = ""
		rec.ErrorDetails = nil
	}

	return *rec, l.snapshotLocked(b), true
}

// GetBatch returns a snapshot or false when unknown.
func (l *Ledger) GetBatch(id string) (BatchSnapshot, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.batches[id]
	if !ok {
		return BatchSnapshot{}, false
	}
	return l.snapshotLocked(b), true
}

// ListBatches returns snapshots newest-first.
func (l *Ledger) ListBatches() []BatchSnapshot {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]BatchSnapshot, 0, len(l.order))
	for i := len(l.order) - 1; i >= 0; i-- {
		out = append(out, l.snapshotLocked(l.batches[l.order[i]]))
	}
	return out
}

func (l *Ledger) snapshotLocked(b *batch) BatchSnapshot {
	snap := BatchSnapshot{
		ID:         b.id,
		Epoch:      b.epoch,
		Trigger:    b.trigger,
		CreatedSeq: b.createdSeq,
		Branches:   make([]BranchRecord, 0, len(b.order)),
	}
	for _, id := range b.order {
		rec := *b.branches[id]
		snap.Branches = append(snap.Branches, rec)
		switch rec.Status {
		case BranchSucceeded:
			snap.Succeeded = append(snap.Succeeded, id)
		case BranchFailed:
			snap.Failed = append(snap.Failed, id)
		default:
			snap.Pending = append(snap.Pending, id)
		}
	}
	return snap
}

// itoa avoids importing strconv just for a fallback id.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
