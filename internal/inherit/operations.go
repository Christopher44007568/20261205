package inherit

import (
	"fmt"
	"strings"
	"time"

	"lang-preference-inheritor/internal/locale"
)

// Request/response contracts for the HTTP layer.

type RunInheritanceRequest struct {
	Scenario    string                `json:"scenario"`
	TaskID      string                `json:"task_id"`
	Resolutions map[string]Resolution `json:"resolutions"`
}

type RetryInheritanceRequest struct {
	TaskID      string                `json:"task_id"`
	Scenario    string                `json:"scenario"`
	Resolutions map[string]Resolution `json:"resolutions"`
}

type ResolveItemRequest struct {
	ItemKey     string `json:"item_key"`
	Field       string `json:"field"`
	Value       string `json:"value"`
	Source      string `json:"source"`
	ConfirmedBy string `json:"confirmed_by"`
}

type WritebackRequest struct {
	TaskID      string                `json:"task_id"`
	Resolutions map[string]Resolution `json:"resolutions"`
	ConfirmedBy string                `json:"confirmed_by"`
}

type MigrationRequest struct {
	TaskID         string   `json:"task_id"`
	InjectFailures []string `json:"inject_failures"`
}

// WritebackResult is returned after a successful backend write-back.
type WritebackResult struct {
	Preference Preference      `json:"preference"`
	Writeback  WritebackRecord `json:"writeback"`
	BoundTask  TaskRecord      `json:"bound_task"`
	Report     *Report         `json:"report"`
}

func apiError(status int, code, message string, retryable bool, details map[string]any) *APIError {
	return &APIError{Status: status, Code: code, Message: message, Retryable: retryable, Details: details}
}

// SourceRecordsInOrder returns the three live sources in the conventional
// order: anonymous session, device region, local account.
func (s *Store) SourceRecordsInOrder() []SourceRecord {
	out := make([]SourceRecord, 0, len(s.sessions.Records)+len(s.devices.Records)+len(s.accounts.Records))
	out = append(out, s.sessions.Records...)
	out = append(out, s.devices.Records...)
	out = append(out, s.accounts.Records...)
	return out
}

func (s *Store) buildLiveReportLocked(task *TaskRecord, binding *RetryBinding, migration *MigrationResult) *Report {
	state := cloneState(s.state)
	return BuildReport(BuildInput{
		Scenario:      "live",
		Now:           time.Now(),
		Deterministic: false,
		StoreVersion:  state.StoreVersion,
		Sources:       s.SourceRecordsInOrder(),
		Legacy:        append([]LegacySetting(nil), s.legacy.Records...),
		Confirmations: state.Confirmations,
		Task:          task,
		RetryBinding:  binding,
		Current:       state.Current,
		History:       state.MigrationHistory,
		Writebacks:    state.Writebacks,
		Tasks:         state.Tasks,
		Migration:     migration,
	})
}

func (s *Store) createTaskLocked(kind, scenario, retryOf string, version int) TaskRecord {
	attempt := 1
	if retryOf != "" {
		for _, t := range s.state.Tasks {
			if t.ID == retryOf {
				attempt = t.Attempt + 1
				break
			}
		}
	}
	task := TaskRecord{
		ID: newID("task"), Kind: kind, Version: version, Scenario: scenario,
		Status: TaskRunning, RetryOf: retryOf, Attempt: attempt, CreatedAt: time.Now(),
	}
	s.state.Tasks = append(s.state.Tasks, task)
	return task
}

func (s *Store) upsertTaskLocked(task TaskRecord) {
	for i := range s.state.Tasks {
		if s.state.Tasks[i].ID == task.ID {
			s.state.Tasks[i] = task
			return
		}
	}
	s.state.Tasks = append(s.state.Tasks, task)
}

func (s *Store) findTaskLocked(id string) *TaskRecord {
	for i := range s.state.Tasks {
		if s.state.Tasks[i].ID == id {
			return &s.state.Tasks[i]
		}
	}
	return nil
}

func mergeConfirmationsLocked(into map[string]Resolution, incoming map[string]Resolution, now time.Time) {
	for key, res := range incoming {
		if res.ItemKey == "" {
			res.ItemKey = key
		}
		if res.ConfirmedAt.IsZero() {
			res.ConfirmedAt = now
		}
		into[key] = res
	}
}

// RunInheritance creates a fresh task bound to the current store version and
// returns the merged report.
func (s *Store) RunInheritance(req RunInheritanceRequest) (*Report, *APIError) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	mergeConfirmationsLocked(s.state.Confirmations, req.Resolutions, now)
	task := s.createTaskLocked("inheritance", req.Scenario, "", s.state.StoreVersion)
	completed := now
	task.Status = TaskCompleted
	task.CompletedAt = &completed
	task.Message = "继承归并完成，任务绑定当前存储版本"
	s.upsertTaskLocked(task)
	if err := s.persistStateLocked(); err != nil {
		return nil, apiError(500, "persist_failed", "任务状态写入本地失败: "+err.Error(), true, nil)
	}
	report := s.buildLiveReportLocked(&task, nil, nil)
	return report, nil
}

// RetryInheritance always issues a NEW task bound to the CURRENT store
// version. A supplied stale task (for example after a write-back bumped the
// version) is marked superseded and the retry binding explains the rebound.
func (s *Store) RetryInheritance(req RetryInheritanceRequest) (*Report, *RetryBinding, *APIError) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	mergeConfirmationsLocked(s.state.Confirmations, req.Resolutions, now)

	var old *TaskRecord
	if req.TaskID != "" {
		old = s.findTaskLocked(req.TaskID)
		if old == nil {
			return nil, nil, apiError(404, "task_not_found", "找不到要重试的任务: "+req.TaskID, false,
				map[string]any{"task_id": req.TaskID})
		}
	}
	currentVersion := s.state.StoreVersion
	newTask := s.createTaskLocked("inheritance_retry", req.Scenario, req.TaskID, currentVersion)
	completed := now
	newTask.Status = TaskCompleted
	newTask.CompletedAt = &completed

	binding := &RetryBinding{
		Rebound:        true,
		CurrentVersion: currentVersion,
		NewTaskID:      newTask.ID,
		NewTaskKind:    newTask.Kind,
	}
	if old != nil {
		binding.PreviousTaskID = old.ID
		binding.PreviousVersion = old.Version
		old.Status = TaskSuperseded
		s.upsertTaskLocked(*old)
		newTask.Message = fmt.Sprintf("重试已绑定当前版本 v%d 的新任务；旧任务 %s（v%d）已归档为被取代", currentVersion, old.ID, old.Version)
		if old.Version < currentVersion {
			binding.Message = fmt.Sprintf("后台写回使存储版本从 v%d 升至 v%d；重试不再绑定旧版本任务，已创建当前版本 v%d 的新任务 %s", old.Version, currentVersion, currentVersion, newTask.ID)
		} else {
			binding.Message = fmt.Sprintf("重试创建绑定当前版本 v%d 的新任务 %s（原任务 %s）", currentVersion, newTask.ID, old.ID)
		}
	} else {
		newTask.Message = fmt.Sprintf("重试任务绑定当前存储版本 v%d", currentVersion)
		binding.Message = fmt.Sprintf("未携带旧任务，已直接创建绑定当前版本 v%d 的新任务 %s", currentVersion, newTask.ID)
	}
	s.upsertTaskLocked(newTask)
	if err := s.persistStateLocked(); err != nil {
		return nil, nil, apiError(500, "persist_failed", "重试任务写入本地失败: "+err.Error(), true, nil)
	}
	report := s.buildLiveReportLocked(&newTask, binding, nil)
	return report, binding, nil
}

// ResolveItem records one field-level confirmation and returns the refreshed
// report so the UI can update that conflict card item by item.
func (s *Store) ResolveItem(req ResolveItemRequest) (*Report, *APIError) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	provisional := s.buildLiveReportLocked(nil, nil, nil)
	var target *Conflict
	for i := range provisional.Conflicts {
		if provisional.Conflicts[i].ItemKey == req.ItemKey || provisional.Conflicts[i].ID == req.ItemKey {
			target = &provisional.Conflicts[i]
			break
		}
	}
	if target == nil {
		return nil, apiError(404, "conflict_not_found", "未找到需要逐项确认的冲突字段: "+req.ItemKey, false,
			map[string]any{"item_key": req.ItemKey})
	}
	value := strings.TrimSpace(req.Value)
	if value == "" {
		return nil, apiError(400, "empty_resolution", "确认值不能为空", false, nil)
	}
	matchedSource := req.Source
	optionMatch := false
	for _, opt := range target.Options {
		if opt.Value == value {
			optionMatch = true
			if matchedSource == "" {
				matchedSource = opt.Source
			}
		}
	}
	norm := locale.Normalize(value)
	if !optionMatch && !norm.Valid {
		return nil, apiError(400, "invalid_resolution", "确认值不是受支持的语言代码: "+value, false,
			map[string]any{"reasons": norm.Reasons})
	}
	if !optionMatch && norm.Valid {
		value = norm.Canonical
	}
	res := Resolution{
		ItemKey: target.ItemKey, Field: target.Field, Value: value,
		Source: matchedSource, ConfirmedBy: req.ConfirmedBy, ConfirmedAt: now,
	}
	s.state.Confirmations[target.ItemKey] = res
	if err := s.persistStateLocked(); err != nil {
		return nil, apiError(500, "persist_failed", "确认结果写入本地失败: "+err.Error(), true, nil)
	}
	return s.buildLiveReportLocked(nil, nil, nil), nil
}

// Writeback commits the confirmed preference to the local account profile and
// bumps the store version. A task bound to an older version is rejected with
// 409 stale_task_binding so the UI must retry against a current new task.
func (s *Store) Writeback(req WritebackRequest) (*WritebackResult, *APIError) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	mergeConfirmationsLocked(s.state.Confirmations, req.Resolutions, now)

	var bound *TaskRecord
	if req.TaskID != "" {
		bound = s.findTaskLocked(req.TaskID)
		if bound == nil {
			return nil, apiError(404, "task_not_found", "写回绑定的任务不存在: "+req.TaskID, false,
				map[string]any{"task_id": req.TaskID})
		}
		if bound.Version != s.state.StoreVersion {
			return nil, apiError(409, "stale_task_binding",
				fmt.Sprintf("任务 %s 绑定的是 v%d，当前存储版本为 v%d；写回前请先通过重试绑定当前版本的新任务", bound.ID, bound.Version, s.state.StoreVersion),
				true, map[string]any{
					"task_id": bound.ID, "task_version": bound.Version,
					"current_version": s.state.StoreVersion,
					"retry_endpoint":  "/api/v1/inherit/retry",
				})
		}
	}
	report := s.buildLiveReportLocked(bound, nil, nil)
	if !report.Final.CanWriteBack || report.Final.PendingConflicts > 0 {
		pending := []string{}
		for _, cf := range report.Conflicts {
			if cf.Status == ConflictPending {
				pending = append(pending, cf.ItemKey)
			}
		}
		return nil, apiError(409, "conflicts_pending", "仍有冲突字段未逐项确认，不能写回偏好", false,
			map[string]any{"pending_items": pending})
	}
	code := report.Final.Code
	fallback := []string{}
	if fb, ok := report.Final.ResolvedFields["fallback"]; ok && fb != "" {
		fallback = append(fallback, fb)
	}
	accountUpdated := false
	for i := range s.accounts.Records {
		if s.accounts.Records[i].Source == SourceAccount {
			s.accounts.Records[i].Locale = code
			s.accounts.Records[i].UpdatedAt = now
			if len(fallback) > 0 {
				s.accounts.Records[i].Fallback = fallback
			}
			accountUpdated = true
		}
	}
	if !accountUpdated {
		s.accounts.Records = append(s.accounts.Records, SourceRecord{
			Source: SourceAccount, RecordID: "acct-local-001", OwnerID: "acct-local-001",
			Locale: code, Fallback: fallback, UpdatedAt: now,
		})
	}
	fromVersion := s.state.StoreVersion
	s.state.StoreVersion = fromVersion + 1
	pref := &Preference{
		OwnerID:         "acct-local-001",
		Language:        code,
		DisplayName:     report.Final.DisplayName,
		Direction:       report.Final.Direction,
		Fallback:        fallback,
		ConfirmedFields: report.Final.ResolvedFields,
		Source:          report.Final.Basis,
		UpdatedAt:       now,
		StoreVersion:    s.state.StoreVersion,
	}
	s.state.Current = pref
	wb := WritebackRecord{
		ID: newID("wb"), At: now, TaskID: req.TaskID,
		FromVersion: fromVersion, ToVersion: s.state.StoreVersion,
		Language: code, Resolutions: len(report.Final.ResolvedFields),
	}
	s.state.Writebacks = append(s.state.Writebacks, wb)
	if bound != nil {
		completed := now
		bound.Status = TaskCompleted
		bound.CompletedAt = &completed
		bound.Message = fmt.Sprintf("偏好已写回本地账户资料：%s（v%d）", code, s.state.StoreVersion)
		s.upsertTaskLocked(*bound)
	}
	if err := s.persistSourcesLocked(); err != nil {
		return nil, apiError(500, "persist_failed", "账户资料写回失败: "+err.Error(), true, nil)
	}
	if err := s.persistStateLocked(); err != nil {
		return nil, apiError(500, "persist_failed", "写回状态持久化失败: "+err.Error(), true, nil)
	}
	finalReport := s.buildLiveReportLocked(bound, nil, nil)
	resultBound := TaskRecord{}
	if bound != nil {
		resultBound = *bound
	}
	return &WritebackResult{Preference: *pref, Writeback: wb, BoundTask: resultBound, Report: finalReport}, nil
}

// RunMigration executes the legacy-settings migration with atomic commit
// semantics. A failed/staged run changes no preference and no legacy record.
func (s *Store) RunMigration(req MigrationRequest) (*Report, *MigrationResult, *APIError) {
	return s.runMigration(req, "")
}

// RetryMigration creates a new migration task bound to the current version
// and runs the batch again (failures from the previous attempt were rolled
// back, so the legacy batch is still pending).
func (s *Store) RetryMigration(req MigrationRequest, previousTaskID string) (*Report, *MigrationResult, *APIError) {
	return s.runMigration(req, previousTaskID)
}

func (s *Store) runMigration(req MigrationRequest, retryOf string) (*Report, *MigrationResult, *APIError) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	kind := "migration"
	if retryOf != "" {
		kind = "migration_retry"
	}
	task := s.createTaskLocked(kind, "", retryOf, s.state.StoreVersion)
	legacySnapshot := append([]LegacySetting(nil), s.legacy.Records...)
	result := ExecuteMigration(legacySnapshot, req.InjectFailures, now, task.ID, s.state.StoreVersion)

	if !result.Committed {
		task.Status = TaskPartialFail
		task.Message = result.Message
		completed := now
		task.CompletedAt = &completed
		s.upsertTaskLocked(task)
		if err := s.persistStateLocked(); err != nil {
			return nil, result, apiError(500, "persist_failed", "迁移任务状态写入失败: "+err.Error(), true, nil)
		}
		report := s.buildLiveReportLocked(&task, nil, result)
		return report, result, nil
	}

	for i := range s.legacy.Records {
		s.legacy.Records[i].Status = StatusArchived
		migratedAt := now
		s.legacy.Records[i].MigratedAt = &migratedAt
	}
	archived := append([]LegacySetting(nil), s.legacy.Records...)
	historyRecord := MigrationHistoryRecord{
		ID: newID("mh"), TaskID: task.ID, At: now,
		FromVersion: result.FromVersion, ToVersion: result.ToVersion,
		Count: len(archived), NewLanguage: result.StagedLanguage, Archived: archived,
	}
	preservedCurrent := s.state.Current != nil && s.state.Current.Source == "user_confirmation"
	if preservedCurrent && s.state.Current.Language != "" {
		historyRecord.NewLanguage = s.state.Current.Language
	}
	s.state.MigrationHistory = append(s.state.MigrationHistory, historyRecord)
	s.state.StoreVersion = result.ToVersion

	if !preservedCurrent && result.StagedLanguage != "" {
		for i := range s.accounts.Records {
			if s.accounts.Records[i].Source == SourceAccount {
				s.accounts.Records[i].Locale = result.StagedLanguage
				s.accounts.Records[i].UpdatedAt = now
			}
		}
		s.state.Current = &Preference{
			OwnerID: "acct-local-001", Language: result.StagedLanguage,
			DisplayName: locale.DisplayName(result.StagedLanguage),
			Direction:   locale.Direction(result.StagedLanguage),
			Source:      "migration", UpdatedAt: now, StoreVersion: s.state.StoreVersion,
		}
	}
	task.Status = TaskCompleted
	completed := now
	task.CompletedAt = &completed
	task.Message = result.Message
	s.upsertTaskLocked(task)
	if err := s.persistSourcesLocked(); err != nil {
		return nil, result, apiError(500, "persist_failed", "迁移结果写入本地资料失败: "+err.Error(), true, nil)
	}
	if err := s.persistStateLocked(); err != nil {
		return nil, result, apiError(500, "persist_failed", "迁移历史写入失败: "+err.Error(), true, nil)
	}
	report := s.buildLiveReportLocked(&task, nil, result)
	return report, result, nil
}

// LatestTask returns the most recent task record, or nil.
func (s *Store) LatestTask() *TaskRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.state.Tasks) == 0 {
		return nil
	}
	t := s.state.Tasks[len(s.state.Tasks)-1]
	return &t
}
