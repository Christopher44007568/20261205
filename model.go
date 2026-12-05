package main

import "time"

type Language struct {
	Code      string `json:"code"`
	Label     string `json:"label"`
	Native    string `json:"native"`
	Direction string `json:"direction"`
}

type Section struct {
	ID        string `json:"id"`
	ConceptID string `json:"conceptId"`
	Title     string `json:"title"`
	Anchor    string `json:"anchor"`
	Summary   string `json:"summary"`
	HTML      string `json:"html"`
}

type DocumentVersion struct {
	Language string    `json:"language"`
	Sections []Section `json:"sections"`
}

type Link struct {
	ID            string `json:"id"`
	OldAnchor     string `json:"oldAnchor"`
	FullPath      string `json:"fullPath"`
	Source        string `json:"source"`
	Language      string `json:"language"`
	TargetConcept string `json:"targetConcept,omitempty"`
	Status        string `json:"status"`
	Note          string `json:"note,omitempty"`
	RepairedAt    string `json:"repairedAt,omitempty"`
	DetachedFrom  string `json:"detachedFrom,omitempty"`
	DetachedAt    string `json:"detachedAt,omitempty"`
}

type Concept struct {
	ID         string            `json:"id"`
	Anchor     string            `json:"anchor"`
	Titles     map[string]string `json:"titles"`
	AnchorMap  map[string]string `json:"anchorMap"`
	SectionIDs map[string]string `json:"sectionIds"`
	Health     string            `json:"health"`
}

type ValidationIssue struct {
	Code       string   `json:"code"`
	Language   string   `json:"language"`
	SectionID  string   `json:"sectionId"`
	Title      string   `json:"title"`
	ConceptID  string   `json:"conceptId,omitempty"`
	Message    string   `json:"message"`
	SectionIDs []string `json:"sectionIds,omitempty"`
}

type Validation struct {
	Valid       bool              `json:"valid"`
	IssueCount  int               `json:"issueCount"`
	Publishable bool              `json:"publishable"`
	Issues      []ValidationIssue `json:"issues"`
	CheckedAt   string            `json:"checkedAt"`
	Policy      string            `json:"policy"`
}

type RenderHints struct {
	AnchorPrefix     string `json:"anchorPrefix"`
	ScrollContainer  string `json:"scrollContainer"`
	TitleIndependent bool   `json:"titleIndependent"`
}

type MockPayload struct {
	Version        string                     `json:"version"`
	Languages      []Language                 `json:"languages"`
	ActiveLanguage string                     `json:"activeLanguage"`
	Documents      map[string]DocumentVersion `json:"documents"`
	Concepts       []Concept                  `json:"concepts"`
	Links          []Link                     `json:"links"`
	Validation     Validation                 `json:"validation"`
	Render         RenderHints                `json:"render"`
	GeneratedAt    string                     `json:"generatedAt"`
}

type ProxyResponse struct {
	Status     string            `json:"status"`
	StatusCode int               `json:"statusCode"`
	Message    string            `json:"message"`
	Source     string            `json:"source"`
	RequestID  string            `json:"requestId"`
	FetchedAt  string            `json:"fetchedAt"`
	LatencyMS  int64             `json:"latencyMs"`
	Cache      string            `json:"cache"`
	Renderable bool              `json:"renderable"`
	Headers    map[string]string `json:"headers"`
	Payload    *MockPayload      `json:"payload,omitempty"`
	Error      string            `json:"error,omitempty"`
}

type StateSnapshot struct {
	Status         string                     `json:"status"`
	Message        string                     `json:"message"`
	PublishedAt    string                     `json:"publishedAt,omitempty"`
	Dirty          bool                       `json:"dirty"`
	Languages      []Language                 `json:"languages"`
	ActiveLanguage string                     `json:"activeLanguage"`
	Documents      map[string]DocumentVersion `json:"documents"`
	Concepts       []Concept                  `json:"concepts"`
	Links          []Link                     `json:"links"`
	Validation     Validation                 `json:"validation"`
	GeneratedAt    string                     `json:"generatedAt"`
}

type PublishResult struct {
	Status      string            `json:"status"`
	Message     string            `json:"message"`
	PublishedAt string            `json:"publishedAt,omitempty"`
	Issues      []ValidationIssue `json:"issues,omitempty"`
	Manifest    []string          `json:"manifest,omitempty"`
}

type MutationResponse struct {
	Status        string        `json:"status"`
	Message       string        `json:"message"`
	Snapshot      StateSnapshot `json:"snapshot"`
	AffectedLinks []string      `json:"affectedLinks,omitempty"`
}

func nowISO() string {
	return time.Now().UTC().Format(time.RFC3339)
}
