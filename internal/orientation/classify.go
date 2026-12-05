package orientation

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
)

// callerLocation returns a stable "file:line" anchor for the caller of the
// helper at the given skip depth. It is used to record where an error
// occurred so the operation log can restore the error position later.
func callerLocation(skip int) string {
	_, file, line, ok := runtime.Caller(skip + 1)
	if !ok {
		return "internal/orientation:unknown"
	}
	if idx := strings.LastIndex(file, "internal/orientation/"); idx >= 0 {
		file = file[idx+len("internal/orientation/"):]
	} else if idx := strings.LastIndex(file, "/"); idx >= 0 {
		file = file[idx+1:]
	}
	return fmt.Sprintf("internal/orientation/%s:%d", file, line)
}

// NewFieldError builds a FieldError and captures the exact call site.
func NewFieldError(stage, field, code, message string) *FieldError {
	return &FieldError{
		Code:     code,
		Field:    field,
		Stage:    stage,
		Message:  message,
		Location: callerLocation(1),
	}
}

// InputVersionOf returns a deterministic content version for any input value:
// sha256 over canonical JSON. Struct fields are emitted in declaration order
// and map keys are sorted by encoding/json, so identical inputs always hash
// identically across runs.
func InputVersionOf(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		raw = []byte(fmt.Sprintf("%v", v))
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// DirectionFromOrientationType maps screen.orientation.type to a coarse axis.
func DirectionFromOrientationType(orientationType string) (Direction, bool) {
	switch {
	case strings.HasPrefix(orientationType, "portrait"):
		return DirectionPortrait, true
	case strings.HasPrefix(orientationType, "landscape"):
		return DirectionLandscape, true
	default:
		return "", false
	}
}

// DirectionFromSize derives the axis from the viewport aspect ratio. A square
// viewport is treated as portrait-stack so the layout always has a defined
// arrangement.
func DirectionFromSize(vp Viewport) Direction {
	if vp.Width > vp.Height {
		return DirectionLandscape
	}
	return DirectionPortrait
}

// SourceLabel returns the human-readable provenance text shown in the demo UI
// and API responses.
func SourceLabel(source Source, reason FallbackReason) string {
	switch source {
	case SourceOrientationAPI:
		return "方向来源：Screen Orientation API（screen.orientation）"
	case SourceSizeFallback:
		switch reason {
		case ReasonAPIUnsupported:
			return "方向来源：尺寸变化候选（浏览器不支持方向 API）"
		case ReasonRotationLocked:
			return "方向来源：尺寸变化候选（系统旋转锁定，API 方向不可信）"
		default:
			return "方向来源：尺寸变化候选（resize / 视口尺寸）"
		}
	default:
		return "方向来源：未知"
	}
}

// ArrangementFor describes region placement for a layout mode.
func ArrangementFor(mode LayoutMode) (arrangement, controls, canvas, description string) {
	switch mode {
	case LayoutLandscapeSplit:
		return "controls-description-side-canvas-main",
			"控制区与文字说明组成左侧栏（上下排列）",
			"画布占据右侧主区域并按实测尺寸重排",
			"文字说明位于左侧栏控制区下方"
	default:
		return "controls-top-canvas-middle-description-bottom",
			"控制区位于顶部，横向排布",
			"画布位于中部并按实测宽度重排",
			"文字说明位于底部通栏"
	}
}

// Classify applies the controller's orientation policy. The browser adapter
// mirrors this function in web/orientation-core.js and cross-checks it against
// the expected oracle carried by every controlled sample.
//
// Policy (matches the task contract):
//  1. Orientation API is authoritative only when supported, not locked and
//     it reports a recognizable type.
//  2. When the API is unsupported, the size/dimension candidate is used and
//     the source is explicitly labelled api-unsupported.
//  3. When the system rotation lock is on, the stale API direction is ignored
//     and the size candidate is used with reason rotation-locked.
//  4. Any other missing/unusable API signal falls back to size changes.
func Classify(obs Observation) Decision {
	sizeDirection := DirectionFromSize(obs.Viewport)
	trigger := "orientation"
	if obs.SizeChanged {
		trigger = "size-change"
	}

	var direction Direction
	var source Source
	var reason FallbackReason
	var basis string

	apiDirection, apiOK := DirectionFromOrientationType(obs.Orientation.Type)
	switch {
	case obs.APISupported && !obs.Locked && apiOK:
		direction = apiDirection
		source = SourceOrientationAPI
		basis = "screen.orientation.type=" + obs.Orientation.Type +
			fmt.Sprintf(" angle=%d", obs.Orientation.Angle)
	case !obs.APISupported:
		direction = sizeDirection
		source = SourceSizeFallback
		reason = ReasonAPIUnsupported
		basis = fmt.Sprintf("viewport %dx%d；方向 API 不可用", obs.Viewport.Width, obs.Viewport.Height)
	case obs.Locked:
		direction = sizeDirection
		source = SourceSizeFallback
		reason = ReasonRotationLocked
		basis = "系统旋转锁定；忽略 API 报告的 " + obs.Orientation.Type +
			fmt.Sprintf("，改用视口 %dx%d", obs.Viewport.Width, obs.Viewport.Height)
	default:
		direction = sizeDirection
		source = SourceSizeFallback
		reason = ReasonSizeChange
		basis = fmt.Sprintf("方向 API 无有效类型，改用视口 %dx%d", obs.Viewport.Width, obs.Viewport.Height)
	}

	mode := LayoutPortraitStack
	if direction == DirectionLandscape {
		mode = LayoutLandscapeSplit
	}
	arrangement, controls, canvas, description := ArrangementFor(mode)

	return Decision{
		Direction:    direction,
		Source:       source,
		SourceReason: reason,
		SourceLabel:  SourceLabel(source, reason),
		Basis:        basis,
		Layout: LayoutPlan{
			Mode:        mode,
			Arrangement: arrangement,
			Controls:    controls,
			Canvas:      canvas,
			Description: description,
			Remeasure:   true,
			Trigger:     trigger,
		},
	}
}

// ValidateObservation checks the signal packet before classification. It
// returns a FieldError whose Location pinpoints the failing stage.
func ValidateObservation(obs Observation) error {
	if obs.Viewport.Width <= 0 || obs.Viewport.Height <= 0 {
		return NewFieldError(
			"validate-observation",
			"viewport.width/height",
			"INVALID_VIEWPORT",
			fmt.Sprintf("视口尺寸必须为正数，收到 %dx%d", obs.Viewport.Width, obs.Viewport.Height),
		)
	}
	if obs.Viewport.Width > 20000 || obs.Viewport.Height > 20000 {
		return NewFieldError(
			"validate-observation",
			"viewport",
			"VIEWPORT_TOO_LARGE",
			fmt.Sprintf("视口尺寸超出受控范围（<=20000），收到 %dx%d", obs.Viewport.Width, obs.Viewport.Height),
		)
	}
	if obs.APISupported && obs.Orientation.Type != "" {
		if _, ok := DirectionFromOrientationType(obs.Orientation.Type); !ok {
			return NewFieldError(
				"validate-observation",
				"orientation.type",
				"UNKNOWN_ORIENTATION_TYPE",
				"无法识别的 orientation.type: "+obs.Orientation.Type,
			)
		}
	}
	return nil
}
