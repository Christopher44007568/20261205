package negotiate

import "strings"

// Profile identifiers exposed by the versioned HTTP API.
const (
	VersionV1          = "v1"           // baseline legacy profile (C1)
	VersionV2Region    = "v2-region"    // region chain change (branch A)
	VersionV2Normalize = "v2-normalize" // weight normalization change (branch B)
	VersionV2          = "v2"           // combined current profile (default)
)

// VersionInfo describes one negotiator version shown in the UI.
type VersionInfo struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Profile     string `json:"profile"`
	Revision    string `json:"revision"`
	Description string `json:"description"`
	Current     bool   `json:"current"`
}

// Versions is the ordered version registry. Results are always tagged with
// the version that produced them so different negotiation revisions can be
// compared side by side.
var Versions = []VersionInfo{
	{
		ID: VersionV1, Label: "v1 · 基线加权协商", Profile: "legacy",
		Revision: "negotiation-baseline-v1", Current: false,
		Description: "按 q 降序，精确标记命中后回退到主语言；无效权重静默按 1 处理，重复标签保留首次。",
	},
	{
		ID: VersionV2Region, Label: "v2-region · 地区变体逐级回退", Profile: "region",
		Revision: "change/region-variant", Current: false,
		Description: "在基线之上增加脚本/地区多级回退链：zh-Hant-TW → zh-Hant → zh，逐级尝试并记录层级。",
	},
	{
		ID: VersionV2Normalize, Label: "v2-normalize · 权重与重复规范化", Profile: "normalize",
		Revision: "change/weight-normalize", Current: false,
		Description: "先规范化偏好列表：无效权重安全回退/钳制并告警，重复语言合并保留最高 q 并记录来源。",
	},
	{
		ID: VersionV2, Label: "v2 · 合并版（当前默认）", Profile: "combined",
		Revision: "main", Current: true,
		Description: "整合两处并行改动：完整规范化 + 多级变体链；手动覆盖始终优先于自动协商。",
	},
}

// VersionLabel returns the human label for a version id.
func VersionLabel(id string) string {
	for _, v := range Versions {
		if v.ID == id {
			return v.Label
		}
	}
	return id
}

// Engine runs negotiation. The zero value is ready to use.
type Engine struct{}

// NewEngine returns a new engine.
func NewEngine() *Engine { return &Engine{} }

// Profile identifiers for the four versioned negotiation profiles.
const (
	ProfileLegacy    = "legacy"    // v1 baseline
	ProfileRegion    = "region"    // v2-region: leveled variant chain (change A)
	ProfileNormalize = "normalize" // v2-normalize: hardened list normalization (change B)
	ProfileCombined  = "combined"  // v2: both parallel changes integrated
)

// SupportedVersions lists every accepted version id in registry order.
func SupportedVersions() []string {
	return []string{VersionV1, VersionV2Region, VersionV2Normalize, VersionV2}
}

// NormalizeVersion resolves an empty version to the API default (v2) and
// reports whether the id is known. Direct engine callers that pass "" keep
// the historical v1 default inside Negotiate.
func NormalizeVersion(version string) (string, bool) {
	if version == "" {
		return VersionV2, true
	}
	for _, id := range SupportedVersions() {
		if id == version {
			return version, true
		}
	}
	return version, false
}

// Negotiate dispatches to the profile selected by req.Version. The v1 path
// is the original baseline behaviour and stays stable for the restore target.
func (e *Engine) Negotiate(req Request) Result {
	version := req.Version
	if version == "" {
		version = VersionV1
	}
	switch version {
	case VersionV2Region:
		return e.negotiateRegion(req)
	case VersionV2Normalize:
		return e.negotiateNormalized(req, ProfileNormalize)
	case VersionV2:
		return e.negotiateNormalized(req, ProfileCombined)
	default:
		return e.negotiateLegacy(req, version)
	}
}

// negotiateLegacy is the byte-for-byte v1 baseline flow: ParseLegacy plus
// SimpleChain, silent weight fallback and first-wins duplicate dedupe.
func (e *Engine) negotiateLegacy(req Request, version string) Result {
	result := Result{
		Version:      version,
		VersionLabel: VersionLabel(version),
		Profile:      ProfileLegacy,
		Source:       "auto",
		Trace:        make([]TraceStep, 0),
		Warnings:     make([]string, 0),
	}

	available, _ := AvailableIndex(req.Available)
	prefs := ParseLegacy(req.PreferencesText)

	selected := ""
	for pi, pref := range prefs {
		if pref.Weight == 0 {
			result.Trace = append(result.Trace, TraceStep{
				PrefIndex: pi, Raw: pref.Raw, Canonical: pref.Tag.String(), Q: pref.Weight,
				Candidate: pref.Tag.String(), Level: "exact", Matched: false,
				Reason: "权重 q=0 表示不可接受，跳过该偏好",
			})
			continue
		}
		for _, cand := range SimpleChain(pref.Tag) {
			step := TraceStep{
				PrefIndex: pi, Raw: pref.Raw, Canonical: pref.Tag.String(),
				Q: pref.Weight, Candidate: cand.Tag, Level: cand.Level,
			}
			if _, ok := available[cand.Tag]; ok {
				step.Matched = true
				step.Selected = true
				step.Reason = "候选标记命中本地可用语言"
				result.Trace = append(result.Trace, step)
				selected = cand.Tag
				break
			}
			step.Reason = "本地可用集合中不存在该候选标记"
			result.Trace = append(result.Trace, step)
		}
		if selected != "" {
			break
		}
	}

	if selected == "" {
		selected = DefaultSelection(available, extraTags(req.Available))
		if selected != "" {
			result.Trace = append(result.Trace, TraceStep{
				Candidate: selected, Level: "default", Matched: true, Selected: true,
				Reason: "所有偏好均未命中，回退到本地默认语言",
			})
		} else {
			result.Warnings = append(result.Warnings, "本地可用语言集合为空，无法协商")
		}
	}

	result.AutoSelected = selected
	result.Selected = selected
	result.SelectedName = Label(selected)

	applyOverride(&result, req.Override, available)
	return result
}

func extraTags(available []string) []string {
	_, extra := AvailableIndex(available)
	return extra
}

// applyOverride gives a valid manual override precedence over the automatic
// result. An override outside the available set is rejected with a warning
// and auto negotiation remains in effect.
func applyOverride(result *Result, override string, available map[string]string) {
	override = strings.TrimSpace(override)
	if override == "" {
		return
	}
	key := ParseTag(override).String()
	if _, ok := available[key]; !ok {
		result.Warnings = append(result.Warnings,
			"手动覆盖语言 "+key+" 不在当前可用集合中，覆盖未生效，保持自动协商结果")
		return
	}
	result.Source = "manual_override"
	result.Override = key
	result.Selected = key
	result.SelectedName = Label(key)
}
