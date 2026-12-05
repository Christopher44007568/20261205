package density

import (
	"fmt"
	"path/filepath"
	"sort"
	"sync"
)

// Outcome is the result of submitting or retrying a modification.
type Outcome struct {
	Change   Change
	State    State
	Queued   bool
	Replayed bool
}

// Regulator is the concurrency-safe density adjustment coordinator. Every
// modification is serialized by mu and receives a monotonic Seq; applied
// changes bump State.Revision.
type Regulator struct {
	mu       sync.Mutex
	clock    Clock
	dataFile string

	state     State
	deps      map[string]bool
	changes   map[string]*Change
	order     []*Change
	queue     []*Change // active pending entries, in Seq order
	snapshots []Snapshot
	clientIDs map[string]string
	idSeq     int64
}

// NewRegulator creates a regulator. When dataDir is non-empty the state,
// queue and audit log are persisted as JSON and reloaded on startup so the
// recovery path can be exercised across restarts.
func NewRegulator(dataDir string, clock Clock) (*Regulator, error) {
	if clock == nil {
		clock = defaultClock()
	}
	r := &Regulator{
		clock:     clock,
		deps:      cloneDeps(DefaultDependencies),
		changes:   map[string]*Change{},
		clientIDs: map[string]string{},
	}
	now := clock()
	r.state = DefaultState(now)
	r.snapshots = []Snapshot{{
		Revision: 0, Seq: 0, ChangeID: "init", State: r.state, At: now,
	}}
	if dataDir != "" {
		if err := r.load(dataDir); err != nil {
			return nil, err
		}
		r.dataFile = filepath.Join(dataDir, "density-regulator.json")
	}
	return r, nil
}

func cloneDeps(in map[string]bool) map[string]bool {
	out := make(map[string]bool, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// State returns a copy of the current density state.
func (r *Regulator) State() State {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.state
}

// Dependencies returns a copy of the dependency readiness map.
func (r *Regulator) Dependencies() map[string]bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return cloneDeps(r.deps)
}

// SetDependency flips a dependency's readiness and returns the full map.
func (r *Regulator) SetDependency(name string, ready bool) map[string]bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.deps[name] = ready
	r.persistLocked()
	return cloneDeps(r.deps)
}

// Queue returns the active recoverable queue (pending changes) in Seq order.
func (r *Regulator) Queue() []Change {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Change, 0, len(r.queue))
	for _, ch := range r.queue {
		out = append(out, *ch)
	}
	return out
}

// Changes returns the full audit log in submission order.
func (r *Regulator) Changes() []Change {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Change, 0, len(r.order))
	for _, ch := range r.order {
		out = append(out, *ch)
	}
	return out
}

// ChangeByID returns one change record.
func (r *Regulator) ChangeByID(id string) (Change, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ch, ok := r.changes[id]
	if !ok {
		return Change{}, false
	}
	return *ch, true
}

// Submit validates, orders and applies (or queues) a density modification.
func (r *Regulator) Submit(req *SubmitRequest) (*Outcome, error) {
	if req == nil {
		req = &SubmitRequest{}
	}
	if err := req.Normalize(); err != nil {
		return nil, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	// Idempotent retry with the same client id returns the original record.
	if req.ClientID != "" {
		if existingID, ok := r.clientIDs[req.ClientID]; ok {
			if ch, ok := r.changes[existingID]; ok {
				return &Outcome{Change: *ch, State: r.state, Replayed: true, Queued: ch.Status == StatusPending}, nil
			}
		}
	}

	if req.BaseRevision > 0 && req.BaseRevision != r.state.Revision {
		return nil, &ConflictError{Base: req.BaseRevision, Current: r.state.Revision}
	}

	now := r.clock()
	r.idSeq++
	seq := r.state.Seq + 1
	r.state.Seq = seq
	ch := &Change{
		ID:           fmt.Sprintf("ch-%04d", r.idSeq),
		Seq:          seq,
		ClientID:     req.ClientID,
		Kind:         req.Kind,
		Source:       req.Source,
		Preset:       req.Preset,
		ResetSource:  req.ResetSource,
		Requires:     append([]string(nil), req.Requires...),
		BaseRevision: req.BaseRevision,
		Status:       StatusPending,
		Retryable:    true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if req.Tokens != nil {
		tok := *req.Tokens
		ch.Tokens = &tok
	}
	if req.ClientID != "" {
		r.clientIDs[req.ClientID] = ch.ID
	}
	r.changes[ch.ID] = ch
	r.order = append(r.order, ch)

	missing := r.missingDepsLocked(ch.Requires)
	ch.MissingDeps = missing
	if len(missing) > 0 {
		ch.Status = StatusPending
		ch.QueueState = QueueStateQueued
		ch.Reason = "dependency_missing"
		ch.ReasonText = fmt.Sprintf("依赖未满足，调节保留待定并转入可恢复队列：%s", joinNames(missing))
		r.queue = append(r.queue, ch)
		r.state.UpdatedAt = now
		r.persistLocked()
		return &Outcome{Change: *ch, State: r.state, Queued: true}, nil
	}

	if err := r.applyLocked(ch, req.Origin); err != nil {
		ch.Status = StatusFailed
		ch.Reason = "apply_failed"
		ch.ReasonText = err.Error()
		ch.UpdatedAt = r.clock()
		r.persistLocked()
		return nil, err
	}
	r.persistLocked()
	return &Outcome{Change: *ch, State: r.state}, nil
}

// Origin is accepted from requests for custom records (slider vs api).
// It is carried on the request via the extra field below.

func (r *Regulator) missingDepsLocked(requires []string) []string {
	var missing []string
	for _, name := range requires {
		if !r.deps[name] {
			missing = append(missing, name)
		}
	}
	return missing
}

func joinNames(names []string) string {
	out := ""
	for i, n := range names {
		if i > 0 {
			out += "、"
		}
		out += n
	}
	return out
}

// applyLocked mutates state for an already-validated change and records the
// applied revision + snapshot. Caller holds mu.
func (r *Regulator) applyLocked(ch *Change, origin string) error {
	now := r.clock()
	switch ch.Kind {
	case KindPreset, KindApply:
		preset, ok := Presets[ch.Preset]
		if !ok {
			return fmt.Errorf("%w: 未知预设 %q", ErrInvalidRequest, ch.Preset)
		}
		r.state.Active = string(preset.ID)
		r.state.Preset = preset.ID
		r.state.Source = SourcePreset
		r.state.Tokens = preset.Tokens
	case KindCustom:
		if ch.Tokens == nil {
			return fmt.Errorf("%w: custom change without tokens", ErrInvalidRequest)
		}
		tok := *ch.Tokens
		if err := ValidateCustomTokens(&tok); err != nil {
			return err
		}
		r.state.Revision++
		r.state.Custom = &CustomRecord{
			Tokens:    tok,
			Revision:  r.state.Revision,
			UpdatedAt: now,
			Origin:    originOr(origin, "api"),
		}
		r.state.Active = string(SourceCustom)
		r.state.Source = SourceCustom
		r.state.Tokens = tok
	case KindReset:
		switch ch.ResetSource {
		case SourcePreset:
			// Clear the preset source record: back to factory standard.
			// The independent custom record is intentionally untouched.
			r.state.Preset = PresetStandard
			r.state.Active = string(PresetStandard)
			r.state.Source = SourcePreset
			r.state.Tokens = Presets[PresetStandard].Tokens
		case SourceCustom:
			// Clear only the custom source record; fall back to the last
			// preset. The preset record is intentionally untouched.
			r.state.Custom = nil
			if r.state.Source == SourceCustom || r.state.Active == string(SourceCustom) {
				r.state.Active = string(r.state.Preset)
				r.state.Source = SourcePreset
				r.state.Tokens = Presets[r.state.Preset].Tokens
			}
		default:
			return fmt.Errorf("%w: 未知重置来源 %q", ErrInvalidRequest, ch.ResetSource)
		}
		r.state.Revision++
	case KindRestore:
		// Handled by Recover which installs a snapshot before calling this.
		r.state.Revision++
	default:
		return fmt.Errorf("%w: 未知调节类型 %q", ErrInvalidRequest, ch.Kind)
	}

	if ch.Kind != KindCustom && ch.Kind != KindReset && ch.Kind != KindRestore {
		r.state.Revision++
	}
	r.state.UpdatedAt = now

	ch.Status = StatusApplied
	ch.QueueState = ""
	ch.Reason = ""
	ch.ReasonText = ""
	ch.Retryable = false
	ch.MissingDeps = nil
	ch.Revision = r.state.Revision
	ch.UpdatedAt = now
	appliedAt := now
	ch.AppliedAt = &appliedAt
	snapState := r.state
	ch.ResultState = &snapState
	r.snapshots = append(r.snapshots, Snapshot{
		Revision: r.state.Revision, Seq: ch.Seq, ChangeID: ch.ID,
		State: r.state, At: now,
	})
	return nil
}

func originOr(origin, fallback string) string {
	if origin == "" {
		return fallback
	}
	return origin
}

// Retry re-evaluates one queued change against current dependencies and
// applies it when the dependency condition is now satisfied.
func (r *Regulator) Retry(id string) (*Outcome, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ch, ok := r.changes[id]
	if !ok {
		return nil, ErrNotFound{ID: id}
	}
	if ch.Status != StatusPending {
		return &Outcome{Change: *ch, State: r.state, Queued: false}, nil
	}
	ch.Attempts++
	ch.UpdatedAt = r.clock()
	missing := r.missingDepsLocked(ch.Requires)
	ch.MissingDeps = missing
	if len(missing) > 0 {
		ch.ReasonText = fmt.Sprintf("依赖仍未满足：%s", joinNames(missing))
		r.persistLocked()
		return &Outcome{Change: *ch, State: r.state, Queued: true}, nil
	}
	if ch.BaseRevision > 0 && ch.BaseRevision != r.state.Revision {
		ch.Status = StatusBlocked
		ch.QueueState = ""
		ch.Retryable = false
		ch.Reason = "base_revision_conflict"
		ch.ReasonText = fmt.Sprintf("基础版本 %d 与当前版本 %d 不一致，请重新提交", ch.BaseRevision, r.state.Revision)
		r.removeFromQueueLocked(ch)
		r.persistLocked()
		return &Outcome{Change: *ch, State: r.state}, &ConflictError{Base: ch.BaseRevision, Current: r.state.Revision}
	}
	if err := r.applyLocked(ch, "retry"); err != nil {
		ch.Status = StatusFailed
		ch.Reason = "apply_failed"
		ch.ReasonText = err.Error()
		r.removeFromQueueLocked(ch)
		r.persistLocked()
		return nil, err
	}
	r.removeFromQueueLocked(ch)
	r.persistLocked()
	return &Outcome{Change: *ch, State: r.state}, nil
}

func (r *Regulator) removeFromQueueLocked(target *Change) {
	for i, ch := range r.queue {
		if ch.ID == target.ID {
			r.queue = append(r.queue[:i], r.queue[i+1:]...)
			return
		}
	}
}

// Drain retries every pending entry in Seq order. Entries whose dependencies
// are still missing remain pending (and stay ahead of later ones in order).
func (r *Regulator) Drain() DrainReport {
	r.mu.Lock()
	defer r.mu.Unlock()

	var applied []Change
	// Work on a copy of the queue slice; applyLocked mutates records and
	// removes them via removeFromQueueLocked.
	pending := append([]*Change(nil), r.queue...)
	sort.SliceStable(pending, func(i, j int) bool { return pending[i].Seq < pending[j].Seq })
	for _, ch := range pending {
		if ch.Status != StatusPending {
			continue
		}
		ch.Attempts++
		ch.UpdatedAt = r.clock()
		missing := r.missingDepsLocked(ch.Requires)
		ch.MissingDeps = missing
		if len(missing) > 0 {
			ch.ReasonText = fmt.Sprintf("依赖仍未满足：%s", joinNames(missing))
			continue
		}
		if ch.BaseRevision > 0 && ch.BaseRevision != r.state.Revision {
			ch.Status = StatusBlocked
			ch.QueueState = ""
			ch.Retryable = false
			ch.Reason = "base_revision_conflict"
			ch.ReasonText = "基础版本与当前版本不一致"
			r.removeFromQueueLocked(ch)
			continue
		}
		if err := r.applyLocked(ch, "drain"); err != nil {
			ch.Status = StatusFailed
			ch.Reason = "apply_failed"
			ch.ReasonText = err.Error()
			r.removeFromQueueLocked(ch)
			continue
		}
		r.removeFromQueueLocked(ch)
		applied = append(applied, *ch)
	}
	r.persistLocked()
	return DrainReport{Applied: applied, Pending: r.queueValuesLocked(), State: r.state}
}

func (r *Regulator) queueValuesLocked() []Change {
	out := make([]Change, 0, len(r.queue))
	for _, ch := range r.queue {
		out = append(out, *ch)
	}
	return out
}

// DrainReport summarizes a queue drain.
type DrainReport struct {
	Applied []Change `json:"applied"`
	Pending []Change `json:"pending"`
	State   State    `json:"state"`
}

// ErrNotFound is returned when a change/snapshot id does not exist.
type ErrNotFound struct{ ID string }

func (e ErrNotFound) Error() string { return "未找到记录: " + e.ID }

// ConflictError carries the stale base and current revision for HTTP 409.
type ConflictError struct {
	Base    int64
	Current int64
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("密度调节版本冲突：baseRevision=%d，当前 revision=%d", e.Base, e.Current)
}
