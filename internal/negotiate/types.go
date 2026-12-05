// Package negotiate implements browser language preference negotiation.
//
// The package is intentionally self-contained (stdlib only) so the same
// rules can be exercised by the Go HTTP service, by Go unit tests and by
// the Node-based mirror tests used for the browser engine.
package negotiate

// Tag is a parsed BCP-47-ish language tag (language[-script][-region]).
type Tag struct {
	Raw      string
	Language string // primary subtag, lower-case
	Script   string // four-letter script in title case, e.g. "Hant"
	Region   string // two-letter region or three-digit area in upper case
}

// String renders the canonical form language[-Script][-REGION].
func (t Tag) String() string {
	out := t.Language
	if t.Script != "" {
		out += "-" + t.Script
	}
	if t.Region != "" {
		out += "-" + t.Region
	}
	return out
}

// Candidate is one tag tried while walking a fallback chain.
type Candidate struct {
	Tag   string `json:"tag"`
	Level string `json:"level"` // exact | region | script | primary | wildcard | default
	Depth int    `json:"depth"`
}

// Pref is one normalized user preference entry.
type Pref struct {
	Raw    string  `json:"raw"`
	Tag    Tag     `json:"tag"`
	Weight float64 `json:"q"`
	Order  int     `json:"order"`
}

// TraceStep records a single candidate attempt during negotiation.
type TraceStep struct {
	PrefIndex int     `json:"prefIndex"`
	Raw       string  `json:"raw"`
	Canonical string  `json:"canonical"`
	Q         float64 `json:"q"`
	Candidate string  `json:"candidate"`
	Level     string  `json:"level"`
	Matched   bool    `json:"matched"`
	Selected  bool    `json:"selected"`
	Reason    string  `json:"reason"`
}

// Request is a negotiation request accepted by the engine and HTTP API.
type Request struct {
	// PreferencesText is the raw Accept-Language style input.
	PreferencesText string `json:"preferencesText"`
	// Available is the set of locally supported language tags.
	Available []string `json:"available"`
	// Version selects the engine profile: v1 | v2-region | v2-normalize | v2.
	Version string `json:"version"`
	// Override is the user's manual override tag; empty means auto negotiation.
	Override string `json:"override"`
}

// Result is the versioned negotiation outcome with a full trace.
type Result struct {
	Version      string      `json:"version"`
	VersionLabel string      `json:"versionLabel"`
	Profile      string      `json:"profile"`
	Source       string      `json:"source"` // auto | manual_override
	Selected     string      `json:"selected"`
	SelectedName string      `json:"selectedName"`
	AutoSelected string      `json:"autoSelected"`
	Override     string      `json:"override,omitempty"`
	Trace        []TraceStep `json:"trace"`
	Warnings     []string    `json:"warnings"`
	Report       *Report     `json:"report,omitempty"`
}

// Report describes normalization actions applied to the preference list.
type Report struct {
	InputEntries     int              `json:"inputEntries"`
	EffectiveEntries int              `json:"effectiveEntries"`
	WeightFixes      []WeightFix      `json:"weightFixes"`
	Duplicates       []DuplicateMerge `json:"duplicates"`
	Notes            []string         `json:"notes"`
}

// WeightFix records one invalid or out-of-range weight handling action.
type WeightFix struct {
	Raw      string  `json:"raw"`
	Original string  `json:"original"`
	Q        float64 `json:"q"`
	Action   string  `json:"action"` // defaulted | clamped | rounded | excluded
	Detail   string  `json:"detail"`
}

// DuplicateMerge records duplicate language tags merged into one entry.
type DuplicateMerge struct {
	Tag      string   `json:"tag"`
	KeptQ    float64  `json:"keptQ"`
	Count    int      `json:"count"`
	Dropped  []string `json:"dropped"`
	Strategy string   `json:"strategy"` // first_wins | max_q
}
