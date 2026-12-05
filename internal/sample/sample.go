// Package sample builds deterministic, page-consumable layout-shift sample
// records together with the metadata required by the observatory UI.
package sample

// Record is the JSON shape consumed by the browser dashboard. Field names are
// intentionally stable because they are part of the proxy contract.
type Record struct {
	ID             string  `json:"id"`
	SessionID      string  `json:"sessionId"`
	Version        string  `json:"version"`
	OccurredAt     string  `json:"occurredAt"`
	Cause          string  `json:"cause"`
	TargetID       string  `json:"targetId"`
	TargetTag      string  `json:"targetTag"`
	Selector       string  `json:"selector"`
	ContainerID    string  `json:"containerId"`
	ContainerPath  string  `json:"containerPath"`
	FromX          float64 `json:"fromX"`
	FromY          float64 `json:"fromY"`
	ToX            float64 `json:"toX"`
	ToY            float64 `json:"toY"`
	DeltaX         float64 `json:"deltaX"`
	DeltaY         float64 `json:"deltaY"`
	Score          float64 `json:"score"`
	HadRecentInput bool    `json:"hadRecentInput"`
	Source         string  `json:"source"`
}

// Metadata describes the sample payload so the page can detect version drift
// before re-running an observation session.
type Metadata struct {
	SchemaVersion string   `json:"schemaVersion"`
	Generator     string   `json:"generator"`
	GeneratedAt   string   `json:"generatedAt"`
	Seed          int64    `json:"seed"`
	Count         int      `json:"count"`
	Causes        []string `json:"causes"`
	Checksum      string   `json:"checksum"`
}

// Payload is the full response body returned by the proxy.
type Payload struct {
	Metadata Metadata `json:"metadata"`
	Records  []Record `json:"records"`
}

const (
	// SchemaVersion is bumped whenever the record contract changes.
	SchemaVersion = "1.0.0"
	generatorName = "go-proxy-sample-generator"
)

// Cause values are shared with the browser-side classifier.
const (
	CauseInsertion = "discrete-insertion"
	CauseFont      = "font-swap"
	CauseImage     = "image-size-change"
	CauseUnknown   = "unknown"
)

var knownCauses = []string{CauseInsertion, CauseFont, CauseImage, CauseUnknown}
