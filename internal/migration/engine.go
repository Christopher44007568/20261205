package migration

import (
	"fmt"
	"sync"
	"time"
)

// Engine serializes every mutation behind one mutex. A migration is built as
// a complete replacement snapshot and only swapped in after all items pass
// validation, so an injected mid-run failure can never leave old and new codes
// mixed together.
type Engine struct {
	mu    sync.Mutex
	state Snapshot
	runs  []RunRecord
	seq   int
}

func NewEngine() *Engine {
	return &Engine{state: SeedSnapshot(), runs: make([]RunRecord, 0)}
}

func (e *Engine) State() Snapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	return cloneSnapshot(e.state)
}

func (e *Engine) Plan(overrides []Override) Plan {
	e.mu.Lock()
	defer e.mu.Unlock()
	return BuildPlan(e.state, overrides)
}

func (e *Engine) Runs() []RunRecord {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]RunRecord, len(e.runs))
	for i := range e.runs {
		out[i] = e.runs[i]
		if e.runs[i].FailedItems != nil {
			out[i].FailedItems = append([]FailedItem(nil), e.runs[i].FailedItems...)
		}
	}
	return out
}

func nextRunID(seq int) string {
	return fmt.Sprintf("run-%04d", seq)
}

func (e *Engine) recordLocked(rec RunRecord) {
	rec.At = time.Now().UTC().Format(time.RFC3339)
	e.runs = append(e.runs, rec)
}

// Execute runs the complete migration as one transaction. A simulated
// transient failure on attempt 1 returns a rolled-back result; retrying with
// attempt 2 succeeds and commits the entire replacement snapshot at once.
func (e *Engine) Execute(req ExecuteRequest) (ExecuteResult, *APIError) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.state.Phase == PhaseMigrated {
		return ExecuteResult{}, apiError(409, "already_migrated",
			"新代码已生效，旧迁移事务不能继续写入；旧入口只提供迁移提示。", false,
			map[string]any{"revision": e.state.Revision, "phase": e.state.Phase})
	}
	if req.BaseRevision != e.state.Revision {
		return ExecuteResult{}, apiError(409, "stale_revision",
			fmt.Sprintf("请求基线 revision=%d，当前 revision=%d；迟到或并发的迁移响应已被拒绝。",
				req.BaseRevision, e.state.Revision), true,
			map[string]any{"base_revision": req.BaseRevision, "current_revision": e.state.Revision})
	}
	if req.Attempt < 1 {
		req.Attempt = 1
	}
	runID := req.RunID
	if runID == "" {
		e.seq++
		runID = nextRunID(e.seq)
	}

	plan := BuildPlan(e.state, req.Overrides)
	if len(plan.Issues) > 0 {
		e.recordLocked(RunRecord{
			RunID: runID, Action: "execute", Status: "invalid", Attempt: req.Attempt,
			Revision: e.state.Revision, BaseRevision: req.BaseRevision,
			Message: "映射校验未通过，事务未启动", Stale: req.ArchivedRunID != "",
		})
		return ExecuteResult{}, apiError(400, "invalid_mapping",
			"存在非法映射，事务未启动。", false, map[string]any{"issues": plan.Issues})
	}
	if !plan.Ready {
		e.recordLocked(RunRecord{
			RunID: runID, Action: "execute", Status: "blocked", Attempt: req.Attempt,
			Revision: e.state.Revision, BaseRevision: req.BaseRevision,
			Message: "仍有无法自动迁移的项目，事务未启动", Stale: req.ArchivedRunID != "",
		})
		return ExecuteResult{}, apiError(422, "unresolved_items",
			"仍有无法自动迁移的项目，必须在执行前指定新代码。", false,
			map[string]any{"unresolved": plan.Unresolved})
	}

	failed := e.injectedFailuresLocked(plan, req)
	if len(failed) > 0 {
		e.recordLocked(RunRecord{
			RunID: runID, Action: "execute", Status: "rolled_back", Attempt: req.Attempt,
			Revision: e.state.Revision, BaseRevision: req.BaseRevision,
			Message: "部分映射失败，整批事务已回滚", FailedItems: failed,
			Stale: req.ArchivedRunID != "",
		})
		return ExecuteResult{
			OK: false, Committed: false, RolledBack: true, RunID: runID,
			Attempt: req.Attempt, Revision: e.state.Revision, Phase: e.state.Phase,
			Counts: plan.Counts, FailedItems: failed,
			Message: fmt.Sprintf("第 %d 次执行中有 %d 项模拟失败；全部写入已回滚，旧代码与偏好保持原样。",
				req.Attempt, len(failed)),
			Confirmation: Confirmation{Confirmed: false, Revision: e.state.Revision},
		}, nil
	}

	next := cloneSnapshot(e.state)
	next.Categories = plan.Categories
	next.Revision = e.state.Revision + 1
	next.Phase = PhaseMigrated
	next.Confirmed = false
	next.ConfirmedRunID = ""
	next.ConfirmedAt = ""
	next.MigratedRunID = runID
	next.MigratedAt = time.Now().UTC().Format(time.RFC3339)

	// Atomic swap: all four categories become new in one assignment.
	e.state = next
	migrated := flattenResolved(next.Categories)
	e.recordLocked(RunRecord{
		RunID: runID, Action: "execute", Status: "committed", Attempt: req.Attempt,
		Revision: e.state.Revision, BaseRevision: req.BaseRevision,
		Message: "全部映射已原子提交，新代码生效", MigratedCount: len(migrated),
		Stale: req.ArchivedRunID != "",
	})
	return ExecuteResult{
		OK: true, Committed: true, RolledBack: false, RunID: runID, Attempt: req.Attempt,
		Revision: e.state.Revision, Phase: e.state.Phase, Counts: countItems(e.state.Categories),
		Migrated: migrated,
		Message: fmt.Sprintf("全部 %d 项已在 revision %d 原子提交，没有新旧代码混用。",
			len(migrated), e.state.Revision),
		Confirmation: Confirmation{Confirmed: false, Revision: e.state.Revision},
	}, nil
}

func (e *Engine) injectedFailuresLocked(plan Plan, req ExecuteRequest) []FailedItem {
	if !req.InjectFailure || req.Attempt != 1 {
		return nil
	}
	reasons := map[string]string{
		"res-in":               "目标资源目录被占用（模拟瞬时故障，可重试）",
		"pref-export-resource": "偏好存储写入超时（模拟瞬时故障，可重试）",
	}
	var failed []FailedItem
	for _, cat := range plan.Categories {
		for _, item := range cat.Items {
			if reason, ok := reasons[item.ID]; ok {
				failed = append(failed, FailedItem{
					ID: item.ID, Kind: item.Kind, Label: item.Label, Old: item.Old,
					Target: item.Target, Reason: reason, Retry: true,
				})
			}
		}
	}
	return failed
}

func flattenResolved(categories []Category) []Item {
	var out []Item
	for _, cat := range categories {
		for _, item := range cat.Items {
			if item.Resolved && item.Target != "" {
				out = append(out, item)
			}
		}
	}
	return out
}
