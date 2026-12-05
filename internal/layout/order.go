package layout

import "bidiform/internal/store"

// TabItem is one stop in the logical tab sequence. TabIndex is independent of
// document direction: switching LTR/RTL must never reorder it.
type TabItem struct {
	Field    string `json:"field"`
	TabIndex int    `json:"tabIndex"`
	LTROnly  bool   `json:"ltrOnly"`
}

// TabOrder returns the logical order derived from the schema order.
func TabOrder(sc store.FormSchema) []TabItem {
	items := make([]TabItem, 0, len(sc.Fields))
	for i, f := range sc.Fields {
		items = append(items, TabItem{Field: f.ID, TabIndex: i + 1, LTROnly: f.LTRHint})
	}
	return items
}
