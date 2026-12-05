package density

import (
	"fmt"
)

// RecoverOptions controls the recovery process.
type RecoverOptions struct {
	// RestoreRevision asks recovery to restore the snapshot at this revision.
	// Zero means queue recovery only.
	RestoreRevision int64 `json:"restoreRevision"`
	// DrainFirst retries the recoverable queue in order before restoring.
	DrainFirst bool `json:"drainFirst"`
}

// RecoverReport is the conventional recovery contract returned by the local
// service.
type RecoverReport struct {
	OK                   bool     `json:"ok"`
	Code                 string   `json:"code,omitempty"`
	Message              string   `json:"message,omitempty"`
	Blocked              bool     `json:"blocked"`
	DrainedApplied       []Change `json:"applied"`
	Pending              []Change `json:"pending"`
	Restored             bool     `json:"restored"`
	RestoreRevision      int64    `json:"restoreRevision,omitempty"`
	NewRevision          int64    `json:"newRevision,omitempty"`
	BlockedBy            []string `json:"blockedBy,omitempty"`
	NewestUnprocessedSeq int64    `json:"newestUnprocessedSeq,omitempty"`
	RestoreChangeID      string   `json:"restoreChangeId,omitempty"`
	State                State    `json:"state"`
}

// Recover runs the recovery process. The ordering rule is the core invariant:
// when newer modifications are still unprocessed (pending in the recoverable
// queue), recovery must NOT directly restore an older version — it reports
// the blocking entries and leaves state untouched.
func (r *Regulator) Recover(opts RecoverOptions) (*RecoverReport, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	report := &RecoverReport{OK: true, State: r.state, DrainedApplied: []Change{}, Pending: []Change{}}

	if opts.DrainFirst {
		drain := r.drainLocked()
		report.DrainedApplied = drain.Applied
		report.Pending = drain.Pending
		report.State = r.state
	} else {
		report.Pending = r.queueValuesLocked()
	}
	if report.DrainedApplied == nil {
		report.DrainedApplied = []Change{}
	}
	if report.Pending == nil {
		report.Pending = []Change{}
	}

	if opts.RestoreRevision <= 0 {
		return report, nil
	}

	target, ok := r.snapshotAtLocked(opts.RestoreRevision)
	if !ok {
		return report, ErrNotFound{ID: fmt.Sprintf("revision=%d", opts.RestoreRevision)}
	}
	report.RestoreRevision = opts.RestoreRevision

	// Find newer modifications that have not been processed yet.
	var blockers []*Change
	var newestSeq int64
	for _, ch := range r.order {
		if ch.Seq > target.Seq && ch.Status == StatusPending {
			blockers = append(blockers, ch)
			if ch.Seq > newestSeq {
				newestSeq = ch.Seq
			}
		}
	}
	if len(blockers) > 0 {
		ids := make([]string, 0, len(blockers))
		for _, ch := range blockers {
			ids = append(ids, ch.ID)
		}
		report.Blocked = true
		report.Code = "newer_changes_unprocessed"
		report.Message = "存在较新且未处理的密度调节修改，不能直接恢复旧版；请先重试/排空可恢复队列"
		report.BlockedBy = ids
		report.NewestUnprocessedSeq = newestSeq
		report.Pending = r.queueValuesLocked()
		report.State = r.state
		r.persistLocked()
		return report, fmt.Errorf("%w: 被 %v 拦截", ErrNewerUnprocessed, ids)
	}

	// No unprocessed newer change: restore the requested snapshot as a new
	// audited modification (history is never rewritten).
	now := r.clock()
	r.idSeq++
	seq := r.state.Seq + 1
	r.state.Seq = seq
	ch := &Change{
		ID:         fmt.Sprintf("ch-%04d", r.idSeq),
		Seq:        seq,
		Kind:       KindRestore,
		Status:     StatusPending,
		Requires:   []string{},
		CreatedAt:  now,
		UpdatedAt:  now,
		Reason:     "restore_revision",
		ReasonText: fmt.Sprintf("恢复到 revision=%d 的快照", opts.RestoreRevision),
	}
	r.changes[ch.ID] = ch
	r.order = append(r.order, ch)

	restored := cloneState(target.State)
	r.state.Active = restored.Active
	r.state.Preset = restored.Preset
	r.state.Source = restored.Source
	r.state.Tokens = restored.Tokens
	if restored.Custom != nil {
		custom := *restored.Custom
		r.state.Custom = &custom
	} else {
		r.state.Custom = nil
	}
	r.state.Revision++
	r.state.UpdatedAt = now

	ch.Status = StatusApplied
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

	report.Restored = true
	report.NewRevision = r.state.Revision
	report.RestoreChangeID = ch.ID
	report.State = r.state
	r.persistLocked()
	return report, nil
}

func (r *Regulator) snapshotAtLocked(revision int64) (Snapshot, bool) {
	// Snapshots are appended in revision order; the initial snapshot is rev 0.
	for _, s := range r.snapshots {
		if s.Revision == revision {
			return s, true
		}
	}
	return Snapshot{}, false
}

func cloneState(in State) State {
	out := in
	if in.Custom != nil {
		c := *in.Custom
		out.Custom = &c
	}
	return out
}

// drainLocked is the lock-held core of Drain.
func (r *Regulator) drainLocked() DrainReport {
	applied := []Change{}
	pending := append([]*Change(nil), r.queue...)
	sortChangesBySeq(pending)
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

func sortChangesBySeq(changes []*Change) {
	for i := 1; i < len(changes); i++ {
		for j := i; j > 0 && changes[j].Seq < changes[j-1].Seq; j-- {
			changes[j], changes[j-1] = changes[j-1], changes[j]
		}
	}
}
