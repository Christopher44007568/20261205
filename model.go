package main

type TaskSample struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status"`
	Priority    string `json:"priority"`
	Assignee    string `json:"assignee"`
	UpdatedAt   string `json:"updatedAt"`
}

type MenuSample struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Icon        string `json:"icon"`
	Shortcut    string `json:"shortcut"`
	Description string `json:"description"`
}

type CalendarSample struct {
	Year     int      `json:"year"`
	Month    int      `json:"month"`
	Selected string   `json:"selected"`
	Marked   []string `json:"marked"`
}

type TreeNode struct {
	ID       string     `json:"id"`
	Label    string     `json:"label"`
	Meta     string     `json:"meta,omitempty"`
	Kind     string     `json:"kind"`
	Children []TreeNode `json:"children,omitempty"`
}

type AccessibleName struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type ShortcutContract struct {
	Action string `json:"action"`
	Keys   string `json:"keys"`
	Scope  string `json:"scope"`
}

type GallerySample struct {
	SchemaVersion string              `json:"schemaVersion"`
	SampleID      string              `json:"sampleId"`
	Revision      string              `json:"revision"`
	Direction     string              `json:"direction"`
	Tasks         []TaskSample        `json:"tasks"`
	Menu          []MenuSample        `json:"menu"`
	Pages         []int               `json:"pages"`
	Calendar      CalendarSample      `json:"calendar"`
	Tree          []TreeNode          `json:"tree"`
	Accessible    []AccessibleName    `json:"accessibleNames"`
	Shortcuts     []ShortcutContract  `json:"shortcuts"`
	Order         map[string][]string `json:"order"`
	Fingerprint   string              `json:"fingerprint"`
}

type ReconcileRequest struct {
	Direction    string   `json:"direction"`
	SelectedID   string   `json:"selectedTaskId"`
	Page         int      `json:"page"`
	Date         string   `json:"date"`
	Expanded     []string `json:"expandedNodeIds"`
	TreeSelected string   `json:"selectedNodeId"`
}

type ReconcileResult struct {
	OK          bool                `json:"ok"`
	SampleID    string              `json:"sampleId"`
	Revision    string              `json:"revision"`
	Direction   string              `json:"direction"`
	Fingerprint string              `json:"fingerprint"`
	Checked     ReconcileRequest    `json:"checked"`
	Order       map[string][]string `json:"order"`
	Accessible  []AccessibleName    `json:"accessibleNames"`
	Shortcuts   []ShortcutContract  `json:"shortcuts"`
	Difference  string              `json:"difference,omitempty"`
}
