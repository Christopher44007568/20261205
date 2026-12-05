package inherit

import (
	"sort"
	"strings"
	"time"

	"lang-preference-inheritor/internal/locale"
)

// SourceLabel returns the Chinese display name of a source.
func SourceLabel(source string) string {
	switch source {
	case SourceAnonymousSession:
		return "匿名会话"
	case SourceDeviceRegion:
		return "设备区域"
	case SourceAccount:
		return "本地账户"
	default:
		return source
	}
}

// Field labels for the item-by-item confirmation UI.
var FieldLabels = map[string]string{
	"locale":   "界面语言",
	"fallback": "回退语言",
}

// BuildInput assembles everything the inheritor needs for one report.
type BuildInput struct {
	Scenario      string
	Now           time.Time
	Deterministic bool
	StoreVersion  int
	Sources       []SourceRecord
	Legacy        []LegacySetting
	Confirmations map[string]Resolution
	Task          *TaskRecord
	RetryBinding  *RetryBinding
	Current       *Preference
	History       []MigrationHistoryRecord
	Writebacks    []WritebackRecord
	Tasks         []TaskRecord
	Migration     *MigrationResult
	IncludeDocs   bool
}

// BuildReport runs the full inheritance pipeline and returns the contract
// report. It is pure apart from the caller-supplied data.
func BuildReport(in BuildInput) *Report {
	now := in.Now
	if now.IsZero() {
		now = time.Now()
	}
	confirmations := in.Confirmations
	if confirmations == nil {
		confirmations = map[string]Resolution{}
	}

	report := &Report{
		Contract:       ContractName,
		ContractRev:    ContractRev,
		Service:        ServiceName,
		Version:        Version,
		Scenario:       in.Scenario,
		Now:            now,
		Deterministic:  in.Deterministic,
		StoreVersion:   in.StoreVersion,
		Task:           in.Task,
		RetryBinding:   in.RetryBinding,
		Current:        in.Current,
		History:        in.History,
		Writebacks:     in.Writebacks,
		Tasks:          in.Tasks,
		Sources:        []SourceView{},
		Issues:         []Issue{},
		Conflicts:      []Conflict{},
		ContractFields: map[string]string{},
	}
	if in.IncludeDocs {
		report.ContractFields = ContractFieldDocs
	}

	views := make([]SourceView, 0, len(in.Sources))
	for _, rec := range in.Sources {
		view := BuildSourceView(rec, now)
		views = append(views, view)
		if !view.Valid {
			report.Issues = append(report.Issues, Issue{
				ID: "iss-invalid-" + rec.RecordID, Kind: IssueInvalidCode, Field: "locale",
				Source: rec.Source, SourceLabel: SourceLabel(rec.Source), RecordID: rec.RecordID,
				RawValue: rec.Locale, Status: "open",
				Message:    SourceLabel(rec.Source) + "上报的语言代码无效：" + strings.Join(view.Reasons, "；"),
				Suggestion: SuggestCode(rec.Locale),
			})
		} else if view.Status == StatusExpired {
			report.Issues = append(report.Issues, Issue{
				ID: "iss-expired-" + rec.RecordID, Kind: IssueExpired, Field: "locale",
				Source: rec.Source, SourceLabel: SourceLabel(rec.Source), RecordID: rec.RecordID,
				RawValue: rec.Locale, Status: "open",
				Message: SourceLabel(rec.Source) + "的语言设置已于 " + view.ExpiresAt.Format("2006-01-02") + " 过期，不参与最终语言",
			})
		}
	}
	report.Sources = views

	report.Conflicts = detectConflicts(views, confirmations, now)
	if report.Conflicts == nil {
		report.Conflicts = []Conflict{}
	}
	for i := range report.Conflicts {
		cf := &report.Conflicts[i]
		if cf.Status == ConflictPending {
			report.Issues = append(report.Issues, Issue{
				ID: cf.ID + "-issue", Kind: cf.Kind, Field: cf.Field, Status: ConflictPending,
				RawValue: joinOptionValues(cf.Options), Message: cf.Message,
			})
		}
	}

	plan := PlanMigration(in.Legacy, now)
	report.MigrationPlan = plan
	for _, item := range plan.Items {
		switch item.Status {
		case StatusInvalid:
			report.Issues = append(report.Issues, Issue{
				ID: "iss-legacy-invalid-" + item.ID, Kind: IssueInvalidCode, Field: "legacy_locale",
				Source: "legacy_settings", SourceLabel: "旧设置", RecordID: item.ID,
				RawValue: item.RawCode, Status: "open", Message: "旧设置 " + item.ID + " 的代码无效：" + item.Reason,
				Suggestion: SuggestCode(item.RawCode),
			})
		case StatusExpired:
			report.Issues = append(report.Issues, Issue{
				ID: "iss-legacy-expired-" + item.ID, Kind: IssueExpired, Field: "legacy_locale",
				Source: "legacy_settings", SourceLabel: "旧设置", RecordID: item.ID,
				RawValue: item.RawCode, Status: "open",
				Message: "旧设置 " + item.ID + " 已过期（" + item.ExpiresAt.Format("2006-01-02") + "），不参与最终语言",
			})
		}
	}

	if in.Migration != nil {
		report.Migration = in.Migration
		for _, failed := range in.Migration.FailedItems {
			report.Issues = append(report.Issues, Issue{
				ID: "iss-mig-failed-" + failed.ID, Kind: IssueMigration, Field: "migration",
				Source: "legacy_settings", SourceLabel: "旧设置迁移", RecordID: failed.ID,
				RawValue: failed.RawCode, Status: "failed", Message: "迁移项 " + failed.ID + " 失败：" + failed.Reason,
			})
		}
	}

	report.LegacyGuard = BuildLegacyGuard(in.Legacy)
	report.Final = resolveFinal(views, report.Conflicts, confirmations)

	if report.History == nil {
		report.History = []MigrationHistoryRecord{}
	}
	if report.Writebacks == nil {
		report.Writebacks = []WritebackRecord{}
	}
	if report.Tasks == nil {
		report.Tasks = []TaskRecord{}
	}

	sort.SliceStable(report.Issues, func(i, j int) bool { return report.Issues[i].ID < report.Issues[j].ID })
	return report
}

// BuildSourceView normalizes one raw source record and classifies its status.
func BuildSourceView(rec SourceRecord, now time.Time) SourceView {
	view := SourceView{
		Source: rec.Source, SourceLabel: SourceLabel(rec.Source), RecordID: rec.RecordID,
		OwnerID: rec.OwnerID, RawCode: rec.Locale, UpdatedAt: rec.UpdatedAt, ExpiresAt: rec.ExpiresAt,
		Fallback: rec.Fallback, Note: rec.Note,
	}
	if rec.Archived {
		view.Valid = true
		view.Status = StatusArchived
		view.Included = false
		view.ExclusionReason = "该来源记录已归档到历史，不再作为活跃来源"
		return view
	}
	norm := locale.Normalize(rec.Locale)
	view.Valid = norm.Valid
	view.AliasUsed = norm.AliasUsed
	view.Reasons = norm.Reasons
	if norm.Valid {
		view.NormalizedCode = norm.Canonical
		view.Macro = norm.Macro
		view.Region = norm.Region
		view.DisplayName = locale.DisplayName(norm.Canonical)
		view.Direction = locale.Direction(norm.Canonical)
	}
	switch {
	case !norm.Valid:
		view.Status = StatusInvalid
		view.Included = false
		view.ExclusionReason = "无效代码，已逐项标记并排除"
	case rec.ExpiresAt != nil && !rec.ExpiresAt.After(now):
		view.Status = StatusExpired
		view.Included = false
		view.ExclusionReason = "设置已过期，不参与最终语言"
	default:
		view.Status = StatusActive
		view.Included = true
	}
	return view
}

type fieldCandidate struct {
	field  string
	value  string
	raw    string
	source string
}

func detectConflicts(views []SourceView, confirmations map[string]Resolution, now time.Time) []Conflict {
	var conflicts []Conflict
	if cf := detectFieldConflict("locale", "界面语言", views, confirmations, now,
		func(v SourceView) (string, string) { return v.NormalizedCode, v.RawCode }); cf != nil {
		conflicts = append(conflicts, *cf)
	}
	if cf := detectFallbackConflict(views, confirmations, now); cf != nil {
		conflicts = append(conflicts, *cf)
	}
	return conflicts
}

func detectFieldConflict(field, fieldLabel string, views []SourceView, confirmations map[string]Resolution, now time.Time,
	pick func(SourceView) (canonical, raw string)) *Conflict {
	var candidates []fieldCandidate
	for _, v := range views {
		if !v.Included {
			continue
		}
		canonical, raw := pick(v)
		if canonical == "" {
			continue
		}
		candidates = append(candidates, fieldCandidate{field: field, value: canonical, raw: raw, source: v.Source})
	}
	if len(candidates) == 0 {
		return nil
	}
	values := uniqueValues(candidates)
	if len(values) <= 1 {
		return nil
	}
	cf := &Conflict{Field: field, FieldLabel: fieldLabel, Status: ConflictPending}
	macro, regional := locale.IsRegionalVariantConflict(values)
	if regional {
		cf.Kind = IssueVariant
		cf.Macro = macro
		cf.ID = "cf-" + field + "-" + macro
		cf.ItemKey = cf.ID
	} else {
		cf.Kind = IssueMismatch
	}
	for _, c := range candidates {
		cf.Options = append(cf.Options, ConflictOption{
			Value: c.value, Label: locale.DisplayName(c.value), Source: c.source,
			SourceLabel: SourceLabel(c.source), RawCode: c.raw,
			Recommended: c.source == SourceAccount,
		})
	}
	cf.Message = fieldLabel + "在多个来源间不一致：" + describeOptions(cf.Options) +
		"。属于" + variantKindText(cf.Kind) + "，请逐项确认采用的取值。"
	applyConfirmation(cf, confirmations, now)
	return cf
}

func detectFallbackConflict(views []SourceView, confirmations map[string]Resolution, now time.Time) *Conflict {
	var candidates []fieldCandidate
	for _, v := range views {
		if !v.Included || len(v.Fallback) == 0 {
			continue
		}
		first := strings.TrimSpace(v.Fallback[0])
		norm := locale.Normalize(first)
		if !norm.Valid {
			continue
		}
		candidates = append(candidates, fieldCandidate{field: "fallback", value: norm.Canonical, raw: first, source: v.Source})
	}
	if len(candidates) == 0 {
		return nil
	}
	values := uniqueValues(candidates)
	if len(values) <= 1 {
		return nil
	}
	cf := &Conflict{Field: "fallback", FieldLabel: FieldLabels["fallback"], Status: ConflictPending}
	macro, regional := locale.IsRegionalVariantConflict(values)
	if regional {
		cf.Kind = IssueVariant
		cf.Macro = macro
		cf.ID = "cf-fallback-" + macro
		cf.ItemKey = cf.ID
	} else {
		cf.Kind = IssueMismatch
	}
	for _, c := range candidates {
		cf.Options = append(cf.Options, ConflictOption{
			Value: c.value, Label: locale.DisplayName(c.value), Source: c.source,
			SourceLabel: SourceLabel(c.source), RawCode: c.raw,
			Recommended: c.source == SourceAccount,
		})
	}
	cf.Message = "回退语言的首选值在来源间不一致：" + describeOptions(cf.Options) + "，请逐项确认。"
	applyConfirmation(cf, confirmations, now)
	return cf
}

func applyConfirmation(cf *Conflict, confirmations map[string]Resolution, now time.Time) {
	res, ok := confirmations[cf.ItemKey]
	if !ok || strings.TrimSpace(res.Value) == "" {
		return
	}
	matched := false
	for _, opt := range cf.Options {
		if opt.Value == res.Value {
			matched = true
			if res.Source == "" {
				res.Source = opt.Source
			}
			break
		}
	}
	if !matched {
		if norm := locale.Normalize(res.Value); norm.Valid {
			matched = true
		}
	}
	if !matched {
		return
	}
	if res.ConfirmedAt.IsZero() {
		res.ConfirmedAt = now
	}
	cf.Resolution = &res
	cf.Status = ConflictResolved
}

func resolveFinal(views []SourceView, conflicts []Conflict, confirmations map[string]Resolution) FinalLanguage {
	final := FinalLanguage{ResolvedFields: map[string]string{}}
	pending := 0
	for _, cf := range conflicts {
		if cf.Field == "" || len(cf.Options) == 0 {
			continue
		}
		if cf.Status == ConflictResolved && cf.Resolution != nil {
			final.ResolvedFields[cf.Field] = cf.Resolution.Value
		} else {
			pending++
		}
	}
	// Fields without a conflict take the unique/agreed active value.
	for _, field := range []string{"locale", "fallback"} {
		if _, set := final.ResolvedFields[field]; set {
			continue
		}
		if cf := findConflict(conflicts, field); cf != nil && len(cf.Options) > 0 {
			continue // pending conflict handled above
		}
		if value := agreedValue(views, field); value != "" {
			final.ResolvedFields[field] = value
		}
	}
	final.PendingConflicts = pending
	code := final.ResolvedFields["locale"]
	if pending > 0 || code == "" {
		final.CanWriteBack = false
		return final
	}
	norm := locale.Normalize(code)
	if !norm.Valid {
		final.PendingConflicts = pending
		return final
	}
	final.Code = norm.Canonical
	final.Language = norm.Macro
	final.DisplayName = locale.DisplayName(norm.Canonical)
	final.Direction = locale.Direction(norm.Canonical)
	if localeConflictResolvedByUser(conflicts) {
		final.Basis = "user_confirmation"
		final.BasisLabel = "用户逐项确认"
	} else if src := basisSource(views, final.Code); src != "" {
		final.Basis = src
		final.BasisLabel = SourceLabel(src)
	} else {
		final.Basis = "registry_default"
		final.BasisLabel = "本地默认"
	}
	final.CanWriteBack = true
	return final
}

func localeConflictResolvedByUser(conflicts []Conflict) bool {
	for _, cf := range conflicts {
		if cf.Field == "locale" && cf.Status == ConflictResolved {
			return true
		}
	}
	return false
}

func findConflict(conflicts []Conflict, field string) *Conflict {
	for i := range conflicts {
		if conflicts[i].Field == field && len(conflicts[i].Options) > 0 {
			return &conflicts[i]
		}
	}
	return nil
}

// agreedValue returns the single value when all active sources agree (or only
// one source supplies the field).
func agreedValue(views []SourceView, field string) string {
	values := map[string]bool{}
	for _, v := range views {
		if !v.Included {
			continue
		}
		switch field {
		case "locale":
			if v.NormalizedCode != "" {
				values[v.NormalizedCode] = true
			}
		case "fallback":
			if len(v.Fallback) > 0 {
				if n := locale.Normalize(v.Fallback[0]); n.Valid {
					values[n.Canonical] = true
				}
			}
		}
	}
	if len(values) == 1 {
		for value := range values {
			return value
		}
	}
	return ""
}

func basisSource(views []SourceView, code string) string {
	for _, src := range []string{SourceAccount, SourceAnonymousSession, SourceDeviceRegion} {
		for _, v := range views {
			if v.Source == src && v.Included && v.NormalizedCode == code {
				return src
			}
		}
	}
	for _, v := range views {
		if v.Included && v.NormalizedCode == code {
			return v.Source
		}
	}
	return ""
}

// PlanMigration classifies every legacy item without mutating anything.
func PlanMigration(legacy []LegacySetting, now time.Time) *MigrationResult {
	res := &MigrationResult{Status: MigrationPlanned, Total: len(legacy), Items: []MigrationItemResult{}}
	for _, l := range legacy {
		item := MigrationItemResult{ID: l.ID, RawCode: LegacyRawCode(l), Source: "legacy_settings", UpdatedAt: l.UpdatedAt, ExpiresAt: l.ExpiresAt}
		if l.Status == StatusArchived || l.MigratedAt != nil {
			item.Status = StatusArchived
			item.Normalized = locale.CanonicalOrEmpty(l.LegacyLang)
			item.Reason = "已在先前成功迁移中归档"
			res.Items = append(res.Items, item)
			continue
		}
		if l.ExpiresAt != nil && !l.ExpiresAt.After(now) {
			item.Status = StatusExpired
			item.Reason = "过期设置不参与迁移与最终语言"
			res.ExpiredCount++
			res.Items = append(res.Items, item)
			continue
		}
		norm := locale.Normalize(item.RawCode)
		if !norm.Valid {
			item.Status = StatusInvalid
			item.Reason = strings.Join(norm.Reasons, "；")
			res.InvalidCount++
			res.Items = append(res.Items, item)
			continue
		}
		item.Normalized = norm.Canonical
		item.Status = "ready"
		res.Items = append(res.Items, item)
	}
	return res
}

// ExecuteMigration simulates/stages the migration. Injection IDs force
// per-item write failures; any failure makes the whole batch non-committing.
func ExecuteMigration(legacy []LegacySetting, inject []string, now time.Time, taskID string, fromVersion int) *MigrationResult {
	plan := PlanMigration(legacy, now)
	injectSet := map[string]bool{}
	for _, id := range inject {
		injectSet[id] = true
	}
	res := &MigrationResult{
		TaskID: taskID, Status: MigrationSucceeded, FromVersion: fromVersion,
		Total: plan.Total, Items: []MigrationItemResult{}, InjectFailures: append([]string{}, inject...),
	}
	res.InvalidCount = plan.InvalidCount
	res.ExpiredCount = plan.ExpiredCount
	var newestReady *MigrationItemResult
	for _, item := range plan.Items {
		switch item.Status {
		case StatusInvalid, StatusExpired, StatusArchived:
			res.Items = append(res.Items, item)
			continue
		case "ready":
			if injectSet[item.ID] {
				failed := item
				failed.Status = "failed"
				failed.Reason = "staged 写入被拒绝（注入的可重试失败）"
				res.Items = append(res.Items, failed)
				res.FailedItems = append(res.FailedItems, failed)
				res.FailedCount++
				continue
			}
			migrated := item
			migrated.Status = "migrated"
			res.Items = append(res.Items, migrated)
			res.MigratedCount++
			if newestReady == nil || item.UpdatedAt.After(newestReady.UpdatedAt) {
				copy := migrated
				newestReady = &copy
			}
		}
	}
	if res.FailedCount > 0 {
		res.Status = MigrationPartialFail
		res.Committed = false
		res.RolledBack = true
		res.Message = "部分迁移项写入失败，整批已回滚：新旧偏好未混用，当前可用偏好保持不变；可绑定当前版本新任务重试。"
		return res
	}
	res.Committed = true
	res.RolledBack = false
	res.ToVersion = fromVersion + 1
	if newestReady != nil {
		res.StagedLanguage = newestReady.Normalized
	}
	res.Message = "迁移成功：有效旧设置已写入新偏好，全部旧设置进入历史归档，不再覆盖新值。"
	return res
}

// BuildLegacyGuard summarizes the old-settings store guard.
func BuildLegacyGuard(legacy []LegacySetting) *LegacyGuard {
	guard := &LegacyGuard{Status: "active_pending"}
	for _, l := range legacy {
		if l.Status == StatusArchived || l.MigratedAt != nil {
			guard.ArchivedCount++
		} else {
			guard.ActiveLegacyCount++
		}
	}
	if guard.ActiveLegacyCount == 0 && guard.ArchivedCount > 0 {
		guard.Status = "archived_to_history"
		guard.OverridesNewValue = false
		guard.Message = "旧设置已全部进入迁移历史，仅作存档，不再覆盖当前新偏好。"
	} else {
		guard.OverridesNewValue = false
		guard.Message = "仍有 " + itoa(guard.ActiveLegacyCount) + " 条待迁移旧设置；它们只进入迁移流程，不直接覆盖当前偏好。"
	}
	return guard
}

// LegacyRawCode combines legacy lang + region fields into one code.
func LegacyRawCode(l LegacySetting) string {
	raw := strings.TrimSpace(l.LegacyLang)
	region := strings.TrimSpace(l.LegacyRegion)
	if region != "" && !strings.ContainsAny(raw, "-_") {
		raw = raw + "-" + region
	}
	return raw
}

// SuggestCode offers a best-effort correction for an invalid raw code.
func SuggestCode(raw string) string {
	key := strings.ToLower(strings.TrimSpace(raw))
	key = strings.ReplaceAll(key, "_", "-")
	if idx := strings.IndexAny(key, "-# "); idx > 0 {
		macro := key[:idx]
		if lang, ok := locale.Registry[macro]; ok {
			return lang.Code
		}
		if mapped, ok := locale.LegacyAliases[macro]; ok {
			return mapped
		}
	}
	if norm := locale.Normalize(raw); norm.Valid {
		return norm.Canonical
	}
	return ""
}

func describeOptions(options []ConflictOption) string {
	parts := make([]string, 0, len(options))
	for _, opt := range options {
		parts = append(parts, opt.Value+"（"+opt.SourceLabel+"）")
	}
	return strings.Join(parts, " vs ")
}

func joinOptionValues(options []ConflictOption) string {
	values := make([]string, 0, len(options))
	for _, opt := range options {
		values = append(values, opt.Value)
	}
	return strings.Join(values, " | ")
}

func variantKindText(kind string) string {
	if kind == IssueVariant {
		return "地区变体冲突（同一语言的不同地区/文字变体）"
	}
	return "语言选择冲突"
}

func uniqueValues(candidates []fieldCandidate) []string {
	seen := map[string]bool{}
	var out []string
	for _, c := range candidates {
		if !seen[c.value] {
			seen[c.value] = true
			out = append(out, c.value)
		}
	}
	sort.Strings(out)
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
