// Package density implements the interface density regulator: three built-in
// presets (relaxed/standard/compact), a separately recorded custom source,
// a recoverable queue for modifications whose dependencies are missing,
// ordered retry/drain and recovery rules that never roll back to an old
// version while newer modifications are still unprocessed.
package density

import (
	"errors"
	"fmt"
	"time"
)

// PresetID identifies one of the three default density levels.
type PresetID string

const (
	PresetRelaxed  PresetID = "relaxed"  // 宽松
	PresetStandard PresetID = "standard" // 标准
	PresetCompact  PresetID = "compact"  // 紧凑
)

// Source records where a density value came from. Preset and custom are
// stored independently and reset only clears its own source.
type Source string

const (
	SourcePreset Source = "preset"
	SourceCustom Source = "custom"
)

// ChangeKind is the kind of density-regulation modification.
type ChangeKind string

const (
	KindPreset  ChangeKind = "preset"  // 切换到预设档位
	KindCustom  ChangeKind = "custom"  // 写入用户自定义尺寸
	KindReset   ChangeKind = "reset"   // 重置某一来源
	KindApply   ChangeKind = "apply"   // 通用密度调节
	KindRecover ChangeKind = "recover" // 恢复队列/版本
	KindRestore ChangeKind = "restore" // 显式恢复旧版本
)

// ChangeStatus is the lifecycle status of a regulator modification.
type ChangeStatus string

const (
	StatusApplied ChangeStatus = "applied" // 已生效
	StatusPending ChangeStatus = "pending" // 待定：依赖缺失，保留在可恢复队列
	StatusFailed  ChangeStatus = "failed"  // 重试后仍失败（参数错误等）
	StatusBlocked ChangeStatus = "blocked" // 恢复被较新未处理修改拦截
)

// Queue status aliases used by the JSON contract so callers can match
// either the domain vocabulary (pending) or the queue vocabulary (queued).
const (
	QueueStateQueued = "queued"
	QueueStateActive = "in_queue"
)

// HitTargetMin is the accessible minimum touch/click target (CSS px).
// Density may shrink rows, icons and text but interactive hit areas never
// go below this floor.
const HitTargetMin = 44

// Tokens are the visual density tokens driven by the regulator.
type Tokens struct {
	RowHeight int     `json:"rowHeight"` // 行高（视觉行，px）
	Spacing   int     `json:"spacing"`   // 间距/留白节奏（px）
	IconSize  int     `json:"iconSize"`  // 图标尺寸（px）
	FontSize  float64 `json:"fontSize"`  // 文字字号（px）
	HitTarget int     `json:"hitTarget"` // 无障碍点击区域下限（px，恒为 44）
}

// Preset is a built-in default density level.
type Preset struct {
	ID     PresetID `json:"id"`
	Label  string   `json:"label"`
	Hint   string   `json:"hint"`
	Tokens Tokens   `json:"tokens"`
}

// PresetOrder is the canonical switcher order: 宽松 → 标准 → 紧凑.
var PresetOrder = []PresetID{PresetRelaxed, PresetStandard, PresetCompact}

// Presets is the immutable default catalog.
var Presets = map[PresetID]Preset{
	PresetRelaxed: {
		ID: PresetRelaxed, Label: "宽松", Hint: "更大行高与留白，适合长时阅读",
		Tokens: Tokens{RowHeight: 56, Spacing: 16, IconSize: 20, FontSize: 15, HitTarget: HitTargetMin},
	},
	PresetStandard: {
		ID: PresetStandard, Label: "标准", Hint: "平衡密度与可读性",
		Tokens: Tokens{RowHeight: 48, Spacing: 12, IconSize: 18, FontSize: 14, HitTarget: HitTargetMin},
	},
	PresetCompact: {
		ID: PresetCompact, Label: "紧凑", Hint: "更高信息密度，图标文字同步收缩",
		Tokens: Tokens{RowHeight: 40, Spacing: 8, IconSize: 16, FontSize: 13, HitTarget: HitTargetMin},
	},
}

// CustomBounds defines the allowed user-customized token ranges.
var CustomBounds = Tokens{
	RowHeight: 36, // min; visual row may be denser, hit targets stay 44
	Spacing:   4,
	IconSize:  14,
	FontSize:  12,
	HitTarget: HitTargetMin,
}

// CustomMax defines the upper bounds for custom tokens.
var CustomMax = Tokens{
	RowHeight: 64,
	Spacing:   24,
	IconSize:  24,
	FontSize:  16,
	HitTarget: HitTargetMin,
}

// DefaultDependencies are the regulator dependencies known to the local
// service. They are ready by default; tests/diagnostics can flip them to
// simulate missing dependencies and exercise the recoverable queue.
var DefaultDependencies = map[string]bool{
	"preset-catalog": true, // 预设档位目录
	"custom-store":   true, // 用户自定义间距存储（独立来源）
	"density-config": true, // 密度调节器配置
}

// CustomRecord is the independently recorded custom source.
type CustomRecord struct {
	Tokens    Tokens    `json:"tokens"`
	Revision  int64     `json:"revision"`
	UpdatedAt time.Time `json:"updatedAt"`
	Origin    string    `json:"origin"`
}

// State is the current density configuration of the regulator.
type State struct {
	Active    string        `json:"active"`           // relaxed|standard|compact|custom
	Preset    PresetID      `json:"preset"`           // last selected preset source
	Source    Source        `json:"source"`           // active source: preset|custom
	Tokens    Tokens        `json:"tokens"`           // effective tokens
	Custom    *CustomRecord `json:"custom,omitempty"` // separate custom record
	Revision  int64         `json:"revision"`         // monotonic applied revision
	Seq       int64         `json:"seq"`              // monotonic modification sequence (incl. queued)
	UpdatedAt time.Time     `json:"updatedAt"`
}

// Change is one concurrent modification request to the regulator and its
// lifecycle record.
type Change struct {
	ID           string       `json:"id"`
	Seq          int64        `json:"seq"`
	ClientID     string       `json:"clientId,omitempty"`
	Kind         ChangeKind   `json:"kind"`
	Source       Source       `json:"source,omitempty"`
	Preset       PresetID     `json:"preset,omitempty"`
	Tokens       *Tokens      `json:"tokens,omitempty"`
	ResetSource  Source       `json:"resetSource,omitempty"`
	Requires     []string     `json:"requires,omitempty"`
	MissingDeps  []string     `json:"missingDeps,omitempty"`
	Status       ChangeStatus `json:"status"`
	QueueState   string       `json:"queueState,omitempty"` // queued|in_queue when pending
	Reason       string       `json:"reason,omitempty"`
	ReasonText   string       `json:"reasonText,omitempty"`
	Retryable    bool         `json:"retryable"`
	Attempts     int          `json:"attempts"`
	BaseRevision int64        `json:"baseRevision,omitempty"`
	Revision     int64        `json:"revision,omitempty"`
	CreatedAt    time.Time    `json:"createdAt"`
	UpdatedAt    time.Time    `json:"updatedAt"`
	AppliedAt    *time.Time   `json:"appliedAt,omitempty"`
	// ResultState is the state snapshot produced when the change applies.
	ResultState *State `json:"resultState,omitempty"`
}

// Snapshot is an applied-state checkpoint used by recovery/restore.
type Snapshot struct {
	Revision int64     `json:"revision"`
	Seq      int64     `json:"seq"`
	ChangeID string    `json:"changeId"`
	State    State     `json:"state"`
	At       time.Time `json:"at"`
}

// SubmitRequest is the conventional request body for a density change.
type SubmitRequest struct {
	Kind         ChangeKind `json:"kind"`
	Preset       PresetID   `json:"preset"`
	Mode         PresetID   `json:"mode"` // alias for preset
	Tokens       *Tokens    `json:"tokens"`
	Custom       *Tokens    `json:"custom"` // alias for tokens
	Source       Source     `json:"source"`
	ResetSource  Source     `json:"resetSource"`
	Requires     []string   `json:"requires"`
	Dependencies []string   `json:"dependencies"` // alias for requires
	BaseRevision int64      `json:"baseRevision"`
	ClientID     string     `json:"clientId"`
	Origin       string     `json:"origin"` // slider|api|retry 等来源标记
}

// Normalize resolves aliases and fills kind-specific default dependencies.
func (r *SubmitRequest) Normalize() error {
	if r.Preset == "" && r.Mode != "" {
		r.Preset = r.Mode
	}
	if r.Tokens == nil && r.Custom != nil {
		r.Tokens = r.Custom
	}
	if r.ResetSource == "" && r.Source != "" && r.Kind == KindReset {
		r.ResetSource = r.Source
	}
	if len(r.Requires) == 0 && len(r.Dependencies) > 0 {
		r.Requires = r.Dependencies
	}
	if r.Kind == "" {
		switch {
		case r.Tokens != nil:
			r.Kind = KindCustom
		case r.ResetSource != "" || r.Source == SourcePreset || r.Source == SourceCustom:
			r.Kind = KindReset
		case r.Preset != "":
			r.Kind = KindPreset
		default:
			r.Kind = KindApply
		}
	}
	switch r.Kind {
	case KindPreset, KindApply:
		if r.Preset == "" {
			r.Preset = PresetStandard
		}
		if _, ok := Presets[r.Preset]; !ok {
			return fmt.Errorf("%w: 未知预设档位 %q", ErrInvalidRequest, r.Preset)
		}
		if len(r.Requires) == 0 {
			r.Requires = []string{"preset-catalog"}
		}
	case KindCustom:
		if r.Tokens == nil {
			return fmt.Errorf("%w: 自定义调节缺少 tokens", ErrInvalidRequest)
		}
		if err := ValidateCustomTokens(r.Tokens); err != nil {
			return err
		}
		if len(r.Requires) == 0 {
			r.Requires = []string{"custom-store"}
		}
	case KindReset:
		if r.ResetSource == "" {
			r.ResetSource = SourcePreset
		}
		if r.ResetSource != SourcePreset && r.ResetSource != SourceCustom {
			return fmt.Errorf("%w: reset.source 只能是 preset 或 custom", ErrInvalidRequest)
		}
		if len(r.Requires) == 0 {
			if r.ResetSource == SourceCustom {
				r.Requires = []string{"custom-store"}
			} else {
				r.Requires = []string{"preset-catalog"}
			}
		}
	case KindRecover, KindRestore:
		// Recovery is driven by dedicated endpoints; accept empty deps.
	default:
		return fmt.Errorf("%w: 未知调节类型 %q", ErrInvalidRequest, r.Kind)
	}
	return nil
}

// ValidateCustomTokens enforces the custom size bounds and the accessibility
// hit-target floor.
func ValidateCustomTokens(t *Tokens) error {
	if t == nil {
		return fmt.Errorf("%w: tokens 为空", ErrInvalidRequest)
	}
	checks := []struct {
		name string
		got  float64
		min  float64
		max  float64
	}{
		{"rowHeight", float64(t.RowHeight), float64(CustomBounds.RowHeight), float64(CustomMax.RowHeight)},
		{"spacing", float64(t.Spacing), float64(CustomBounds.Spacing), float64(CustomMax.Spacing)},
		{"iconSize", float64(t.IconSize), float64(CustomBounds.IconSize), float64(CustomMax.IconSize)},
		{"fontSize", t.FontSize, CustomBounds.FontSize, CustomMax.FontSize},
	}
	for _, c := range checks {
		if c.got < c.min || c.got > c.max {
			return fmt.Errorf("%w: %s=%v 超出允许范围 [%v, %v]", ErrInvalidCustomSize, c.name, c.got, c.min, c.max)
		}
	}
	t.HitTarget = HitTargetMin
	return nil
}

// DefaultState returns the factory state: standard preset active.
func DefaultState(now time.Time) State {
	return State{
		Active:    string(PresetStandard),
		Preset:    PresetStandard,
		Source:    SourcePreset,
		Tokens:    Presets[PresetStandard].Tokens,
		Revision:  0,
		Seq:       0,
		UpdatedAt: now,
	}
}

// ErrInvalidRequest marks a malformed request (HTTP 400).
var ErrInvalidRequest = errors.New("invalid density request")

// ErrInvalidCustomSize marks out-of-range custom tokens (HTTP 400).
var ErrInvalidCustomSize = errors.New("invalid custom density size")

// ErrConflict marks an optimistic-concurrency conflict (HTTP 409).
var ErrConflict = errors.New("density revision conflict")

// ErrNewerUnprocessed marks recovery blocked by newer pending changes.
var ErrNewerUnprocessed = errors.New("newer density modifications are still unprocessed")

// Clock is injectable for deterministic tests.
type Clock func() time.Time

func defaultClock() Clock { return time.Now }
