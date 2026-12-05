// Package cards implements the Go request handler for the container-query
// card orchestrator. It serves page-aligned mock records and deterministic
// SVG card media. The handler never owns or returns the page's business
// selection: selection and keyboard focus live in the browser orchestrator
// and are keyed by stable data-card-id values.
package cards

import "time"

const Schema = "container-card-orchestrator/v1"

// Layout thresholds are container-width thresholds (CSS pixels of the card
// grid itself). They are intentionally not viewport breakpoints.
const (
	CompactMaxWidth  = 560
	StandardMaxWidth = 920
)

// Densities accepted by the mock context echo. The browser owns the actual
// density tokens; the server only validates and echoes the preference.
var ValidDensities = map[string]bool{
	"spacious":    true,
	"comfortable": true,
	"dense":       true,
}

// Metric is one structured指标 slot rendered by a card.
type Metric struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// CardImage describes the fixed-ratio media slot. The width/height ratio is
// reserved by the page so late images never move card positions.
type CardImage struct {
	Src    string `json:"src"`
	Alt    string `json:"alt"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Ratio  string `json:"ratio"`
}

// Card is one stable orchestrator record. Its ID is the stable identity used
// for selection, focus mapping and scroll-anchor restoration.
type Card struct {
	ID       string    `json:"id"`
	TargetID string    `json:"targetId"`
	Order    int       `json:"order"`
	Title    string    `json:"title"`
	Subtitle string    `json:"subtitle"`
	Category string    `json:"category"`
	Summary  string    `json:"summary"`
	Metrics  []Metric  `json:"metrics"`
	Tags     []string  `json:"tags"`
	Image    CardImage `json:"image"`
	// UpdatedAt is generated per response to mirror a mock "last updated".
	UpdatedAt string `json:"updatedAt,omitempty"`
}

// Target describes one orchestration target and the page selectors its
// response is aligned with.
type Target struct {
	ID                string `json:"id"`
	Label             string `json:"label"`
	Description       string `json:"description"`
	OrchestratorID    string `json:"orchestratorId"`
	ContainerSelector string `json:"containerSelector"`
	CardSelector      string `json:"cardSelector"`
}

// LayoutPolicy is the container-width policy shared with the browser kernel.
type LayoutPolicy struct {
	CompactMaxWidth  int            `json:"compactMaxWidth"`
	StandardMaxWidth int            `json:"standardMaxWidth"`
	Modes            []string       `json:"modes"`
	DefaultColumns   map[string]int `json:"defaultColumns"`
}

// Region describes one page slot that the card payload aligns to.
type Region struct {
	Slot        string `json:"slot"`
	Selector    string `json:"selector"`
	Role        string `json:"role"`
	Description string `json:"description"`
}

// Structure is the page-structure contract embedded in every card response.
type Structure struct {
	OrchestratorID    string   `json:"orchestratorId"`
	Layers            []string `json:"layers"`
	ContainerSelector string   `json:"containerSelector"`
	CardSelector      string   `json:"cardSelector"`
	IdentityAttribute string   `json:"identityAttribute"`
	Regions           []Region `json:"regions"`
}

// RecordLock reports that the target snapshot is frozen once produced.
type RecordLock struct {
	State     string `json:"state"`
	TargetID  string `json:"targetId"`
	Revision  int    `json:"revision"`
	Immutable bool   `json:"immutable"`
}

// Context echoes the request context without carrying any selection.
type Context struct {
	TargetID string `json:"targetId"`
	Layout   string `json:"layout"`
	Density  string `json:"density"`
}

// CardResponse is the mock envelope for GET /api/container-cards.
type CardResponse struct {
	Status       string       `json:"status"`
	Schema       string       `json:"schema"`
	RequestID    string       `json:"requestId"`
	GeneratedAt  string       `json:"generatedAt"`
	Context      Context      `json:"context"`
	Target       Target       `json:"target"`
	Structure    Structure    `json:"structure"`
	LayoutPolicy LayoutPolicy `json:"layoutPolicy"`
	RecordLock   RecordLock   `json:"recordLock"`
	// Selection is always nil: the Go mock must not change page selection.
	Selection any    `json:"selection"`
	Cards     []Card `json:"cards"`
}

// TargetsResponse is the envelope for GET /api/container-cards/targets.
type TargetsResponse struct {
	GeneratedAt string       `json:"generatedAt"`
	Policy      LayoutPolicy `json:"policy"`
	Schema      string       `json:"schema"`
	Selection   any          `json:"selection"`
	Status      string       `json:"status"`
	Targets     []Target     `json:"targets"`
}

// RefreshResponse is the envelope for POST /api/container-cards/refresh.
type RefreshResponse struct {
	Status     string     `json:"status"`
	Target     string     `json:"target"`
	Revision   int        `json:"revision"`
	RecordLock RecordLock `json:"recordLock"`
}

// ErrorResponse is the uniform API error body.
type ErrorResponse struct {
	Error  string `json:"error"`
	Status string `json:"status"`
}

func nowUTC() time.Time { return time.Now().UTC() }

func policy() LayoutPolicy {
	return LayoutPolicy{
		CompactMaxWidth:  CompactMaxWidth,
		StandardMaxWidth: StandardMaxWidth,
		Modes:            []string{"compact", "standard", "multi"},
		DefaultColumns: map[string]int{
			"compact":  1,
			"standard": 2,
			"multi":    3,
		},
	}
}

func pageStructure() Structure {
	return Structure{
		OrchestratorID: "primary-orchestrator",
		Layers: []string{
			"#card-scroll",
			"#outer-container",
			"#inner-container",
			"#primary-orchestrator",
			`[data-card-grid="primary"]`,
		},
		ContainerSelector: `[data-card-grid="primary"]`,
		CardSelector:      "[data-card-id]",
		IdentityAttribute: "data-card-id",
		Regions: []Region{
			{Slot: "media", Selector: ".card-media", Role: "presentation", Description: "固定宽高比的图片槽，图片迟到不改变网格尺寸"},
			{Slot: "identity", Selector: ".card-identity / .card-title", Role: "heading", Description: "稳定 data-card-id 与标题"},
			{Slot: "metrics", Selector: ".card-metrics", Role: "status", Description: "Go 模拟的结构化指标"},
			{Slot: "tags", Selector: ".card-tags", Role: "list", Description: "分类标签"},
			{Slot: "actions", Selector: ".card-actions", Role: "action", Description: "选择卡片与键盘操作提示"},
		},
	}
}
