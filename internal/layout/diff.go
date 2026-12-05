package layout

import (
	"fmt"

	"bidiform/internal/store"
)

// ChangeKind enumerates diff entry types.
type ChangeKind string

const (
	ChangeAdded     ChangeKind = "added"
	ChangeRemoved   ChangeKind = "removed"
	ChangeChanged   ChangeKind = "changed"
	ChangeUnchanged ChangeKind = "unchanged"
)

// DiffEntry describes one difference between two business records.
// Source identifies which record contributes the data; Coord is the stable
// todo coordinate (field id + ordinal) used for replay focus.
type DiffEntry struct {
	Kind   ChangeKind `json:"kind"`
	Field  string     `json:"field"`
	Label  string     `json:"label"`
	Source string     `json:"source"`
	Coord  string     `json:"coord"`
	Detail string     `json:"detail"`
}

// DiffSchemas compares two form schemas and emits a stable, ordered diff.
func DiffSchemas(from, to store.FormSchema) []DiffEntry {
	fromFields := map[string]store.FieldSchema{}
	for _, f := range from.Fields {
		fromFields[f.ID] = f
	}
	toFields := map[string]store.FieldSchema{}
	for _, f := range to.Fields {
		toFields[f.ID] = f
	}

	seen := map[string]bool{}
	entries := []DiffEntry{}

	for i, f := range to.Fields {
		seen[f.ID] = true
		coord := fmt.Sprintf("%s#%d", f.ID, i+1)
		old, ok := fromFields[f.ID]
		if !ok {
			entries = append(entries, DiffEntry{
				Kind: ChangeAdded, Field: f.ID, Label: f.Label,
				Source: to.BusinessNo, Coord: coord,
				Detail: fmt.Sprintf("field added in target (type=%s, required=%t)", f.Type, f.Required),
			})
			continue
		}
		if detail, changed := describeChange(old, f); changed {
			entries = append(entries, DiffEntry{
				Kind: ChangeChanged, Field: f.ID, Label: f.Label,
				Source: to.BusinessNo, Coord: coord, Detail: detail,
			})
		} else {
			entries = append(entries, DiffEntry{
				Kind: ChangeUnchanged, Field: f.ID, Label: f.Label,
				Source: from.BusinessNo + " -> " + to.BusinessNo, Coord: coord,
				Detail: "identical schema",
			})
		}
	}
	for i, f := range from.Fields {
		if seen[f.ID] {
			continue
		}
		entries = append(entries, DiffEntry{
			Kind: ChangeRemoved, Field: f.ID, Label: f.Label,
			Source: from.BusinessNo, Coord: fmt.Sprintf("%s#%d", f.ID, i+1),
			Detail: "field removed in target",
		})
	}
	return entries
}

func describeChange(old, new store.FieldSchema) (string, bool) {
	parts := []string{}
	if old.Label != new.Label {
		parts = append(parts, fmt.Sprintf("label %q -> %q", old.Label, new.Label))
	}
	if old.Type != new.Type {
		parts = append(parts, fmt.Sprintf("type %s -> %s", old.Type, new.Type))
	}
	if old.Required != new.Required {
		parts = append(parts, fmt.Sprintf("required %t -> %t", old.Required, new.Required))
	}
	if old.LTRHint != new.LTRHint {
		parts = append(parts, fmt.Sprintf("ltrHint %t -> %t", old.LTRHint, new.LTRHint))
	}
	if len(parts) == 0 {
		return "", false
	}
	return join(parts, "; "), true
}

func join(parts []string, sep string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += sep
		}
		out += p
	}
	return out
}
