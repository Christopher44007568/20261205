package fallback

import (
	"time"

	"fontfallback/internal/fontscan"
	"fontfallback/internal/manifest"
	"fontfallback/internal/store"
)

const (
	ServiceName      = "font-fallback-data"
	APIVersion       = "v1"
	RequestVersion   = "font-fallback-request/1"
	ResponseVersion  = "font-fallback-response/1"
	StatusCovered    = "covered"
	StatusFallback   = "fallback"
	StatusMissing    = "missing"
	StatusUnverified = "unverified"
	RiskCovered      = "covered"
	RiskFallback     = "fallback_required"
	RiskMissing      = "missing_glyph"
	RiskUnverified   = "coverage_unverified"
	RiskLoadWarning  = "candidate_load_warning"
)

type Options struct {
	FontSizePx       float64 `json:"fontSizePx"`
	ContainerWidthPx float64 `json:"containerWidthPx"`
	LineHeight       float64 `json:"lineHeight"`
}

type AnalyzeRequest struct {
	RequestVersion  string            `json:"requestVersion"`
	ManifestVersion string            `json:"manifestVersion"`
	ClientRequestID string            `json:"clientRequestId"`
	LanguageIDs     []string          `json:"languageIds"`
	Assignments     map[string]string `json:"assignments"`
	TextOverrides   map[string]string `json:"textOverrides"`
	Options         Options           `json:"options"`
	DelayMS         int               `json:"delayMs,omitempty"`
}

type Candidate struct {
	Position        int      `json:"position"`
	FontID          string   `json:"fontId"`
	Name            string   `json:"name"`
	Family          string   `json:"family"`
	File            string   `json:"file"`
	ResolvedPath    string   `json:"resolvedPath"`
	Format          string   `json:"format"`
	Role            string   `json:"role"`
	DeclaredScripts []string `json:"declaredScripts"`
	Note            string   `json:"note,omitempty"`
	Loaded          bool     `json:"loaded"`
	LoadError       string   `json:"loadError,omitempty"`
	ActualFamily    string   `json:"actualFamily,omitempty"`
	SHA256          string   `json:"sha256,omitempty"`
	UnitsPerEm      uint16   `json:"unitsPerEm,omitempty"`
}

type GlyphCheck struct {
	FontID    string                `json:"fontId"`
	FontName  string                `json:"fontName"`
	Readable  bool                  `json:"readable"`
	Error     string                `json:"error,omitempty"`
	Evidence  fontscan.CmapEvidence `json:"evidence"`
	AdvanceEm float64               `json:"advanceEm,omitempty"`
	AdvancePx float64               `json:"advancePx,omitempty"`
}

type ResolvedFont struct {
	FontID         string  `json:"fontId"`
	FontName       string  `json:"fontName"`
	GlyphID        uint16  `json:"glyphId"`
	ChainPosition  int     `json:"chainPosition"`
	EvidenceDetail string  `json:"evidenceDetail"`
	AdvancePx      float64 `json:"advancePx"`
}

type GlyphObservation struct {
	Index            int           `json:"index"`
	Char             string        `json:"char"`
	Codepoint        string        `json:"codepoint"`
	CodepointDecimal int           `json:"codepointDecimal"`
	Script           string        `json:"script"`
	Status           string        `json:"status"`
	Resolved         *ResolvedFont `json:"resolved,omitempty"`
	Attempts         []GlyphCheck  `json:"attempts"`
}

type EvidenceGroup struct {
	Status      string       `json:"status"`
	Char        string       `json:"char"`
	Codepoint   string       `json:"codepoint"`
	Script      string       `json:"script"`
	Occurrences int          `json:"occurrences"`
	Positions   []int        `json:"positions"`
	Checks      []GlyphCheck `json:"checks"`
}

type LayoutLine struct {
	Index   int     `json:"index"`
	Text    string  `json:"text"`
	WidthPx float64 `json:"widthPx"`
}

type LayoutReport struct {
	Basis                 string       `json:"basis"`
	FontSizePx            float64      `json:"fontSizePx"`
	ContainerWidthPx      float64      `json:"containerWidthPx"`
	LineHeight            float64      `json:"lineHeight"`
	LineHeightPx          float64      `json:"lineHeightPx"`
	AdvanceWidthPx        float64      `json:"advanceWidthPx"`
	EstimatedLines        int          `json:"estimatedLines"`
	EstimatedHeightPx     float64      `json:"estimatedHeightPx"`
	NaturalLineHeightEm   float64      `json:"naturalLineHeightEm"`
	Lines                 []LayoutLine `json:"lines"`
	EstimatedAdvanceRunes int          `json:"estimatedAdvanceRunes"`
}

type LayoutDiff struct {
	WidthDeltaPx      float64 `json:"widthDeltaPx"`
	WidthDeltaPercent float64 `json:"widthDeltaPercent"`
	LinesDelta        int     `json:"linesDelta"`
	HeightDeltaPx     float64 `json:"heightDeltaPx"`
	WidthChanged      bool    `json:"widthChanged"`
	LinesChanged      bool    `json:"linesChanged"`
	Summary           string  `json:"summary"`
}

type Summary struct {
	TotalRunes          int      `json:"totalRunes"`
	CoveredRunes        int      `json:"coveredRunes"`
	PrimaryCoveredRunes int      `json:"primaryCoveredRunes"`
	FallbackRunes       int      `json:"fallbackRunes"`
	MissingRunes        int      `json:"missingRunes"`
	UnverifiedRunes     int      `json:"unverifiedRunes"`
	DistinctMissing     int      `json:"distinctMissing"`
	DistinctUnverified  int      `json:"distinctUnverified"`
	RiskLevel           string   `json:"riskLevel"`
	RiskLabel           string   `json:"riskLabel"`
	CoverageStatus      string   `json:"coverageStatus"`
	Reasons             []string `json:"reasons"`
}

type LanguageResult struct {
	LanguageID         string             `json:"languageId"`
	Label              string             `json:"label"`
	NativeLabel        string             `json:"nativeLabel"`
	Script             string             `json:"script"`
	TextUsed           string             `json:"textUsed"`
	TextSource         string             `json:"textSource"`
	Candidates         []Candidate        `json:"candidates"`
	BaselineIDs        []string           `json:"baselineCandidateIds"`
	EffectiveIDs       []string           `json:"effectiveCandidateIds"`
	Glyphs             []GlyphObservation `json:"glyphs"`
	MissingEvidence    []EvidenceGroup    `json:"missingEvidence"`
	UnverifiedEvidence []EvidenceGroup    `json:"unverifiedEvidence"`
	FallbackEvidence   []GlyphObservation `json:"fallbackEvidence"`
	Summary            Summary            `json:"summary"`
	BaselineLayout     LayoutReport       `json:"baselineLayout"`
	CurrentLayout      LayoutReport       `json:"currentLayout"`
	LayoutDiff         LayoutDiff         `json:"layoutDiff"`
	AnalyzedAt         time.Time          `json:"analyzedAt"`
}

type Data struct {
	Service          string           `json:"service"`
	APIVersion       string           `json:"apiVersion"`
	RequestVersion   string           `json:"requestVersion"`
	ResponseVersion  string           `json:"responseVersion"`
	ManifestVersion  string           `json:"manifestVersion"`
	StringsVersion   string           `json:"stringsVersion"`
	SelectionVersion string           `json:"selectionVersion"`
	ClientRequestID  string           `json:"clientRequestId,omitempty"`
	AnalyzedAt       time.Time        `json:"analyzedAt"`
	LanguageCount    int              `json:"languageCount"`
	Languages        []LanguageResult `json:"languages"`
	Persistence      *store.Proof     `json:"persistence,omitempty"`
	Warnings         []string         `json:"warnings"`
}

type ManifestView struct {
	Manifest        manifest.Manifest    `json:"manifest"`
	Strings         manifest.StringsFile `json:"strings"`
	RequestVersion  string               `json:"requestVersion"`
	ResponseVersion string               `json:"responseVersion"`
}
