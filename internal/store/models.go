package store

import "time"

// ViewportSpec describes one test viewport (CSS pixels).
type ViewportSpec struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// ElementRef points at the DOM element a finding belongs to. Selector is a
// stable CSS path; the other fields help humans recognise the element.
type ElementRef struct {
	Selector  string `json:"selector"`
	TagName   string `json:"tagName"`
	ID        string `json:"id,omitempty"`
	ClassName string `json:"className,omitempty"`
	TextHint  string `json:"textHint,omitempty"`
}

// Evidence holds the raw measurements that support a finding. Values are CSS
// pixels unless the key says otherwise.
type Evidence struct {
	Metric    string             `json:"metric"`
	Threshold string             `json:"threshold"`
	Values    map[string]float64 `json:"values"`
	Note      string             `json:"note,omitempty"`
}

// Finding is one zoom/layout defect attached to a page + viewport + zoom combo.
type Finding struct {
	ID          string     `json:"id"`
	PageID      string     `json:"pageId"`
	PageVersion string     `json:"pageVersion"`
	ViewportID  string     `json:"viewportId"`
	Zoom        float64    `json:"zoom"`
	Kind        string     `json:"kind"`
	Severity    string     `json:"severity"`
	Element     ElementRef `json:"element"`
	Message     string     `json:"message"`
	Evidence    Evidence   `json:"evidence"`
	Status      string     `json:"status"` // open | resolved
	DetectedAt  time.Time  `json:"detectedAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// ComboResult is the stored audit result for one page/viewport/zoom combination.
type ComboResult struct {
	PageID        string       `json:"pageId"`
	PageVersion   string       `json:"pageVersion"`
	ViewportID    string       `json:"viewportId"`
	Viewport      ViewportSpec `json:"viewport"`
	Zoom          float64      `json:"zoom"`
	EngineVersion string       `json:"engineVersion"`
	ScrollOK      bool         `json:"scrollOk"`
	ScrollNote    string       `json:"scrollNote"`
	Canceled      bool         `json:"canceled"`
	FindingIDs    []string     `json:"findingIds"`
	RanAt         time.Time    `json:"ranAt"`
}

// PageRecord tracks an editable test page and its content version.
type PageRecord struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Path      string    `json:"path"`
	Version   string    `json:"version"`
	Size      int       `json:"size"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// State is the full persisted document.
type State struct {
	Pages    map[string]*PageRecord  `json:"pages"`
	Findings map[string]*Finding     `json:"findings"`
	Combos   map[string]*ComboResult `json:"combos"`
}

func newState() *State {
	return &State{
		Pages:    map[string]*PageRecord{},
		Findings: map[string]*Finding{},
		Combos:   map[string]*ComboResult{},
	}
}
