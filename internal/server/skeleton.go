package server

// SkeletonEnvelope is the deliberately stable response contract used by the
// flow designer shell. Every request returns the same field skeleton, even
// when the requested mock delay or direction changes.
type SkeletonEnvelope struct {
	SchemaVersion  string   `json:"schemaVersion"`
	RequestID      string   `json:"requestId"`
	Direction      string   `json:"direction"`
	ResponseTimeMs float64  `json:"responseTimeMs"`
	ServerTime     string   `json:"serverTime"`
	Skeleton       Skeleton `json:"skeleton"`
	Canvas         Canvas   `json:"canvas"`
	Nodes          []Node   `json:"nodes"`
	Edges          []Edge   `json:"edges"`
	Panels         []Panel  `json:"panels"`
	Menus          []Menu   `json:"menus"`
	Statuses       []Status `json:"statuses"`
}

type Skeleton struct {
	Version      string   `json:"version"`
	Fields       []string `json:"fields"`
	NodeFields   []string `json:"nodeFields"`
	EdgeFields   []string `json:"edgeFields"`
	PanelFields  []string `json:"panelFields"`
	MenuFields   []string `json:"menuFields"`
	StatusFields []string `json:"statusFields"`
}

type Canvas struct {
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	Grid          int    `json:"grid"`
	LogicalOrigin string `json:"logicalOrigin"`
}

type Node struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Label       string `json:"label"`
	Code        string `json:"code"`
	Status      string `json:"status"`
	X           int    `json:"x"`
	Y           int    `json:"y"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	Lane        string `json:"lane"`
	Description string `json:"description"`
}

type Edge struct {
	ID            string `json:"id"`
	Source        string `json:"source"`
	Target        string `json:"target"`
	Label         string `json:"label"`
	Code          string `json:"code"`
	DirectionHint string `json:"directionHint"`
}

type Panel struct {
	ID     string   `json:"id"`
	Side   string   `json:"side"`
	Title  string   `json:"title"`
	Fields []string `json:"fields"`
}

type Menu struct {
	ID      string   `json:"id"`
	Trigger string   `json:"trigger"`
	Align   string   `json:"align"`
	Items   []string `json:"items"`
}

type Status struct {
	ID     string `json:"id"`
	NodeID string `json:"nodeId"`
	Value  string `json:"value"`
	Tone   string `json:"tone"`
}

func fixedSkeleton() Skeleton {
	return Skeleton{
		Version:      "flow-skeleton.v1",
		Fields:       []string{"schemaVersion", "requestId", "direction", "responseTimeMs", "serverTime", "skeleton", "canvas", "nodes", "edges", "panels", "menus", "statuses"},
		NodeFields:   []string{"id", "kind", "label", "code", "status", "x", "y", "width", "height", "lane", "description"},
		EdgeFields:   []string{"id", "source", "target", "label", "code", "directionHint"},
		PanelFields:  []string{"id", "side", "title", "fields"},
		MenuFields:   []string{"id", "trigger", "align", "items"},
		StatusFields: []string{"id", "nodeId", "value", "tone"},
	}
}

func fixedCanvas() Canvas {
	return Canvas{Width: 960, Height: 600, Grid: 20, LogicalOrigin: "inline-start"}
}
