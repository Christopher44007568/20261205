package inherit

import (
	"time"
)

// Scenario is a fixed, reproducible fixture bundle for the Go test endpoint
// and the UI scenario switcher. All timestamps are anchored to ScenarioNow so
// expired/invalid handling is deterministic.
type Scenario struct {
	Name        string          `json:"name"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Highlights  []string        `json:"highlights"`
	Now         time.Time       `json:"now"`
	Sources     []SourceRecord  `json:"sources"`
	Legacy      []LegacySetting `json:"legacy"`
	InjectFail  []string        `json:"inject_failures,omitempty"`
	SimulateMig bool            `json:"simulate_migration"`
}

func ts(value string) time.Time {
	t, err := time.ParseInLocation(time.RFC3339, value, time.FixedZone("CST", 8*3600))
	if err != nil {
		panic(err)
	}
	return t
}

func ptrTime(t time.Time) *time.Time { return &t }

const scenarioNow = "2026-12-05T12:00:00+08:00"

// ScenarioCatalog returns all switchable test scenarios in display order.
func ScenarioCatalog() []Scenario {
	now := ts(scenarioNow)
	return []Scenario{
		{
			Name: "all-agree", Title: "三源一致",
			Description: "匿名会话、设备区域与本地账户都选择 zh-CN，无冲突、无无效/过期项。",
			Highlights:  []string{"final=zh-CN", "conflicts=0", "issues=0"},
			Now:         now,
			Sources: []SourceRecord{
				{Source: SourceAnonymousSession, RecordID: "sess-agree-01", Locale: "zh-CN", Fallback: []string{"en-US"}, UpdatedAt: ts("2026-12-04T20:10:00+08:00")},
				{Source: SourceDeviceRegion, RecordID: "dev-agree-01", Locale: "zh-CN", UpdatedAt: ts("2026-12-05T09:00:00+08:00")},
				{Source: SourceAccount, RecordID: "acct-local-001", OwnerID: "acct-local-001", Locale: "zh-CN", Fallback: []string{"en-US", "ja-JP"}, UpdatedAt: ts("2026-12-03T15:00:00+08:00")},
			},
			Legacy: []LegacySetting{
				{ID: "leg-agree-1", SchemaVersion: 1, OwnerID: "acct-local-001", LegacyLang: "zh_CN", UpdatedAt: ts("2026-12-02T10:00:00+08:00")},
				{ID: "leg-agree-2", SchemaVersion: 1, OwnerID: "acct-local-001", LegacyLang: "en_US", UpdatedAt: ts("2026-12-01T10:00:00+08:00")},
			},
			SimulateMig: true,
		},
		{
			Name: "variant-conflict", Title: "地区变体冲突",
			Description: "账户 zh-CN、匿名会话 zh-TW、设备区域 zh-HK 在中文宏观语言下产生地区变体冲突；回退语言也不一致，需逐项确认。",
			Highlights:  []string{"conflicts=2", "kind=regional_variant", "pending=true"},
			Now:         now,
			Sources:     mixedSources(),
			Legacy: []LegacySetting{
				{ID: "leg-var-1", SchemaVersion: 1, OwnerID: "acct-local-001", LegacyLang: "zh_CN", UpdatedAt: ts("2026-12-04T18:00:00+08:00")},
				{ID: "leg-var-2", SchemaVersion: 1, OwnerID: "acct-local-001", LegacyLang: "zh_TW", UpdatedAt: ts("2026-12-02T11:00:00+08:00")},
			},
			SimulateMig: true,
		},
		{
			Name: "invalid-code", Title: "无效代码",
			Description: "设备区域上报 xx-YY（未注册语言/地区），旧设置中出现 zh_CN# 畸形代码；无效项逐项标记并排除，其余来源正常归并。",
			Highlights:  []string{"invalid=2", "excluded=true", "final=zh-CN"},
			Now:         now,
			Sources: []SourceRecord{
				{Source: SourceAnonymousSession, RecordID: "sess-inv-01", Locale: "zh-CN", UpdatedAt: ts("2026-12-04T21:00:00+08:00")},
				{Source: SourceDeviceRegion, RecordID: "dev-inv-01", Locale: "xx-YY", UpdatedAt: ts("2026-12-05T09:20:00+08:00"), Note: "设备只读区域字段"},
				{Source: SourceAccount, RecordID: "acct-local-001", OwnerID: "acct-local-001", Locale: "zh-CN", UpdatedAt: ts("2026-12-03T15:00:00+08:00")},
			},
			Legacy: []LegacySetting{
				{ID: "leg-inv-1", SchemaVersion: 1, OwnerID: "acct-local-001", LegacyLang: "zh_CN#", UpdatedAt: ts("2026-11-28T10:00:00+08:00")},
				{ID: "leg-inv-2", SchemaVersion: 1, OwnerID: "acct-local-001", LegacyLang: "ja_JP", UpdatedAt: ts("2026-11-27T10:00:00+08:00")},
			},
			SimulateMig: true,
		},
		{
			Name: "expired-setting", Title: "过期设置",
			Description: "匿名会话的语言选择已过 TTL（zh-TW，2026-11-25 到期），旧设置中另有一条过期记录；过期项不参与最终语言。",
			Highlights:  []string{"expired=2", "excluded=true", "final=zh-CN"},
			Now:         now,
			Sources: []SourceRecord{
				{Source: SourceAnonymousSession, RecordID: "sess-exp-01", Locale: "zh-TW", UpdatedAt: ts("2026-11-10T20:00:00+08:00"), ExpiresAt: ptrTime(ts("2026-11-25T23:59:59+08:00"))},
				{Source: SourceDeviceRegion, RecordID: "dev-exp-01", Locale: "zh-CN", UpdatedAt: ts("2026-12-05T09:05:00+08:00")},
				{Source: SourceAccount, RecordID: "acct-local-001", OwnerID: "acct-local-001", Locale: "zh-CN", UpdatedAt: ts("2026-12-03T15:00:00+08:00")},
			},
			Legacy: []LegacySetting{
				{ID: "leg-exp-1", SchemaVersion: 1, OwnerID: "acct-local-001", LegacyLang: "zh_HK", UpdatedAt: ts("2026-10-01T10:00:00+08:00"), ExpiresAt: ptrTime(ts("2026-11-01T00:00:00+08:00"))},
				{ID: "leg-exp-2", SchemaVersion: 1, OwnerID: "acct-local-001", LegacyLang: "zh_CN", UpdatedAt: ts("2026-12-02T10:00:00+08:00")},
			},
			SimulateMig: true,
		},
		{
			Name: "migration-partial", Title: "迁移部分失败",
			Description: "5 条旧设置中 1 条无效、1 条过期，2 条在 staged 写入时注入失败；整批回滚，新旧偏好不混用，当前可用偏好保持。",
			Highlights:  []string{"committed=false", "rolled_back=true", "failed=2", "current_kept=true"},
			Now:         now,
			Sources: []SourceRecord{
				{Source: SourceAnonymousSession, RecordID: "sess-mig-01", Locale: "zh-CN", UpdatedAt: ts("2026-12-04T20:00:00+08:00")},
				{Source: SourceDeviceRegion, RecordID: "dev-mig-01", Locale: "zh-CN", UpdatedAt: ts("2026-12-05T09:00:00+08:00")},
				{Source: SourceAccount, RecordID: "acct-local-001", OwnerID: "acct-local-001", Locale: "zh-CN", UpdatedAt: ts("2026-12-03T15:00:00+08:00")},
			},
			Legacy:      mixedLegacy(),
			InjectFail:  []string{"leg-mix-2", "leg-mix-4"},
			SimulateMig: true,
		},
		{
			Name: "mixed", Title: "综合场景（工作台默认）",
			Description: "同时包含地区变体冲突（两个字段）、无效旧代码、过期旧设置与可注入的迁移失败，用于完整演示逐项处理与重试绑定。",
			Highlights:  []string{"conflicts=2", "invalid=1", "expired=1", "migration_retry"},
			Now:         now,
			Sources:     mixedSources(),
			Legacy:      mixedLegacy(),
			SimulateMig: false,
		},
	}
}

// ScenarioByName returns the catalog scenario and true when found.
func ScenarioByName(name string) (Scenario, bool) {
	for _, sc := range ScenarioCatalog() {
		if sc.Name == name {
			return sc, true
		}
	}
	return Scenario{}, false
}

func mixedSources() []SourceRecord {
	return []SourceRecord{
		{Source: SourceAnonymousSession, RecordID: "sess-mix-01", Locale: "zh-TW", Fallback: []string{"en-GB", "ja-JP"}, UpdatedAt: ts("2026-12-04T21:30:00+08:00")},
		{Source: SourceDeviceRegion, RecordID: "dev-mix-01", Locale: "zh-HK", Fallback: []string{"en", "ko-KR"}, UpdatedAt: ts("2026-12-05T09:12:00+08:00"), Note: "设备区域: 香港"},
		{Source: SourceAccount, RecordID: "acct-local-001", OwnerID: "acct-local-001", Locale: "zh-CN", Fallback: []string{"en-US", "ja-JP"}, UpdatedAt: ts("2026-12-03T15:00:00+08:00"), Note: "本地账户资料"},
	}
}

func mixedLegacy() []LegacySetting {
	return []LegacySetting{
		{ID: "leg-mix-1", SchemaVersion: 1, OwnerID: "acct-local-001", LegacyLang: "zh_CN", UpdatedAt: ts("2026-12-04T18:00:00+08:00"), Note: "旧版简体设置"},
		{ID: "leg-mix-2", SchemaVersion: 1, OwnerID: "acct-local-001", LegacyLang: "zh_TW", UpdatedAt: ts("2026-12-02T11:00:00+08:00")},
		{ID: "leg-mix-3", SchemaVersion: 1, OwnerID: "acct-local-001", LegacyLang: "zz-ZZ", UpdatedAt: ts("2026-11-28T10:00:00+08:00"), Note: "无法识别的旧代码"},
		{ID: "leg-mix-4", SchemaVersion: 1, OwnerID: "acct-local-001", LegacyLang: "ja_JP", UpdatedAt: ts("2026-11-27T10:00:00+08:00")},
		{ID: "leg-mix-5", SchemaVersion: 1, OwnerID: "acct-local-001", LegacyLang: "en_US", UpdatedAt: ts("2026-10-20T10:00:00+08:00"), ExpiresAt: ptrTime(ts("2026-11-15T00:00:00+08:00")), Note: "已过有效期的旧设置"},
	}
}

// SeedData is the pristine on-disk local store baseline.
type SeedData struct {
	Sessions []SourceRecord  `json:"sessions"`
	Devices  []SourceRecord  `json:"devices"`
	Accounts []SourceRecord  `json:"accounts"`
	Legacy   []LegacySetting `json:"legacy"`
}

// DefaultSeed matches the "mixed" scenario so the live workbench opens with
// the full item-by-item workload.
func DefaultSeed() SeedData {
	return SeedData{
		Sessions: []SourceRecord{mixedSources()[0]},
		Devices:  []SourceRecord{mixedSources()[1]},
		Accounts: []SourceRecord{mixedSources()[2]},
		Legacy:   mixedLegacy(),
	}
}

// ContractFieldDocs documents the conventional report fields for the test
// endpoint consumers.
var ContractFieldDocs = map[string]string{
	"contract":             "契约标识，固定为 user-language-preference-inheritance",
	"contract_rev":         "契约版本，当前 v1",
	"scenario":             "本次归并使用的场景名，由 ?scenario= 切换",
	"store_version":        "本地偏好存储当前版本；写回/迁移成功后单调递增",
	"task":                 "本次归并绑定的任务，含 task_id 与 version（当前存储版本）",
	"retry_binding":        "重试时的新任务绑定信息；rebound=true 表示已绑定当前版本的新任务",
	"sources[]":            "三个来源的逐项视图：anonymous_session / device_region / account，各自保留来源与原始代码",
	"sources[].status":     "active | invalid | expired | archived",
	"issues[]":             "无效代码、过期设置、迁移失败等逐项问题清单",
	"conflicts[]":          "冲突字段逐项清单；options 保留每个候选的来源，resolution 为逐项确认结果",
	"conflicts[].kind":     "regional_variant_conflict 地区变体冲突 | language_mismatch_conflict",
	"final.code":           "最终语言代码；仍有待确认冲突时为空字符串",
	"final.basis":          "最终值来自哪个来源或用户确认",
	"final.can_write_back": "所有冲突字段已逐项确认、可以写回后台",
	"migration":            "旧设置迁移结果：committed/rolled_back/failed_items，部分失败时整批不提交",
	"migration_history[]":  "迁移成功后旧设置仅进入的历史归档，不再覆盖新值",
	"legacy_guard":         "旧设置守卫：archived_to_history 时 overrides_new_value=false",
}

func scenarioNames() []string {
	catalog := ScenarioCatalog()
	names := make([]string, 0, len(catalog))
	for _, sc := range catalog {
		names = append(names, sc.Name)
	}
	return names
}

func validScenario(name string) bool {
	if name == "" {
		return true
	}
	_, ok := ScenarioByName(name)
	return ok
}
