package migration

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// Confirm locks the completed migration to one run id. A later response with a
// different run id cannot replace this confirmation, and a stale revision is
// rejected before it can touch the snapshot.
func (e *Engine) Confirm(req ConfirmRequest) (Confirmation, *APIError) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if req.Revision != e.state.Revision {
		return Confirmation{}, apiError(409, "stale_confirmation",
			fmt.Sprintf("确认携带 revision=%d，当前已是 revision=%d；迟到确认已被忽略。",
				req.Revision, e.state.Revision), false,
			map[string]any{"revision": req.Revision, "current_revision": e.state.Revision,
				"confirmed_run_id": e.state.ConfirmedRunID})
	}
	if e.state.Confirmed {
		if e.state.ConfirmedRunID == req.RunID {
			return Confirmation{Confirmed: true, ConfirmedRunID: e.state.ConfirmedRunID,
				Revision: e.state.Revision}, nil
		}
		return Confirmation{}, apiError(409, "confirmation_locked",
			"迁移已完成确认，迟到的其他运行不能覆盖确认结果。", false,
			map[string]any{"confirmed_run_id": e.state.ConfirmedRunID, "rejected_run_id": req.RunID})
	}
	record, ok := e.findRunLocked(req.RunID)
	if !ok || record.Status != "committed" || record.Revision != e.state.Revision {
		return Confirmation{}, apiError(409, "unknown_run",
			"找不到与该 revision 匹配的已提交迁移运行。", false,
			map[string]any{"run_id": req.RunID})
	}

	e.state.Confirmed = true
	e.state.ConfirmedRunID = req.RunID
	e.state.ConfirmedAt = time.Now().UTC().Format(time.RFC3339)
	e.recordLocked(RunRecord{
		RunID: req.RunID, Action: "confirm", Status: "confirmed",
		Revision: e.state.Revision, BaseRevision: e.state.Revision,
		Message: "迁移结果已确认并通过并发锁定",
	})
	return Confirmation{Confirmed: true, ConfirmedRunID: req.RunID, Revision: e.state.Revision}, nil
}

func (e *Engine) findRunLocked(runID string) (RunRecord, bool) {
	for i := len(e.runs) - 1; i >= 0; i-- {
		if e.runs[i].RunID == runID {
			return e.runs[i], true
		}
	}
	return RunRecord{}, false
}

// Cancel is a no-op on the snapshot: resources and preferences stay exactly as
// they were. Once a transaction has committed, cancellation is refused.
func (e *Engine) Cancel(runID string) (CancelResult, *APIError) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state.Phase == PhaseMigrated {
		return CancelResult{}, apiError(409, "already_migrated",
			"迁移事务已经提交，不能回退为取消；旧入口已切换为迁移提示。", false,
			map[string]any{"revision": e.state.Revision})
	}
	if runID == "" {
		e.seq++
		runID = nextRunID(e.seq)
	}
	e.recordLocked(RunRecord{
		RunID: runID, Action: "cancel", Status: "canceled",
		Revision: e.state.Revision, BaseRevision: e.state.Revision,
		Message: "用户取消迁移；资源与偏好未改动",
	})
	return CancelResult{
		Canceled: true, Revision: e.state.Revision, Phase: e.state.Phase,
		Message: "迁移已取消：旧 locale、地区别名、资源文件与用户偏好全部保持原样。",
	}, nil
}

func (e *Engine) Reset() Snapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.state = SeedSnapshot()
	e.runs = make([]RunRecord, 0)
	e.seq = 0
	return cloneSnapshot(e.state)
}

// LegacyEntry returns legacy data only while the old codes are still active.
// After migration the old entry is a prompt-only surface: no old code and no
// mixed resource content is returned.
func (e *Engine) LegacyEntry(entry string, write bool) (LegacyEntry, *APIError) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if entry == "" {
		entry = "language-settings"
	}
	if e.state.Phase == PhaseMigrated {
		prompt := "语言代码已迁移到新代码。旧入口不再读写旧资源，请改用新版语言设置。"
		if write {
			return LegacyEntry{}, apiError(409, "migration_required", prompt, false,
				map[string]any{"entry": entry, "blocked": true, "prompt": prompt,
					"revision": e.state.Revision})
		}
		return LegacyEntry{
			Entry: entry, Blocked: true, Phase: e.state.Phase,
			Revision: e.state.Revision, Prompt: prompt,
		}, nil
	}
	return LegacyEntry{
		Entry: entry, Blocked: false, Phase: e.state.Phase, Revision: e.state.Revision,
		OldLocale: "iw", OldRegion: "UK",
		Prompt: "新代码尚未生效，旧入口仍按旧代码读写。",
	}, nil
}

// Sample returns stable, predictable simulated values for the migration
// module. Calling it repeatedly with the same inputs yields the same signature.
func (e *Engine) Sample(attempt int, scenario string) Sample {
	if attempt < 1 {
		attempt = 1
	}
	scenario = strings.TrimSpace(scenario)
	if scenario == "" {
		scenario = "fault-once"
	}
	seed := SeedSnapshot()
	counts := countItems(seed.Categories)
	manualIDs := make([]string, 0)
	for _, cat := range seed.Categories {
		for _, item := range cat.Items {
			if !item.Resolved {
				manualIDs = append(manualIDs, item.ID)
			}
		}
	}
	failureIDs := make([]string, 0)
	if scenario == "fault-once" && attempt == 1 {
		failureIDs = []string{"res-in", "pref-export-resource"}
	}
	signatureInput := fmt.Sprintf("%s|%s|%d|%d|%d|%d|%s|%s",
		"lc-mig-20261205-v1", scenario, attempt, counts.Total, counts.Auto,
		counts.Manual, strings.Join(manualIDs, ","), strings.Join(failureIDs, ","))
	sum := sha256.Sum256([]byte(signatureInput))
	return Sample{
		Module: "legacy-language-code-migration", Scenario: scenario,
		Attempt: attempt, Deterministic: true, Seed: "lc-mig-20261205-v1",
		Signature: hex.EncodeToString(sum[:])[:16], BaseRevision: 0, Counts: counts,
		ManualIDs: manualIDs, FailureIDs: failureIDs, ExpectedRevision: 1,
		ExpectedPhase: PhaseMigrated, ExpectedConfirmed: false,
		Retryable: true, StaleGuard: true, LateResponseRejected: true,
	}
}
