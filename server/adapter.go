package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// ConvertRequest is the table view-model the client sends when it
// wants the table-to-card adapter to produce a card view-model.
type ConvertRequest struct {
	SortKey   string   `json:"sortKey"`
	SortDir   string   `json:"sortDir"`
	Selected  []string `json:"selected"`
	Filter    string   `json:"filter"`
	Visible   []string `json:"visible"`
	Simulate  string   `json:"simulate"` // "fail" forces an adapter error (for retry tests)
	RequestID string   `json:"requestId"`
}

// CardField is one label/value pair inside a card, ordered by column
// priority. Data (record) order is never affected by field order.
type CardField struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value string `json:"value"`
}

type Card struct {
	ID       string      `json:"id"`
	Title    string      `json:"title"`
	Selected bool        `json:"selected"`
	Fields   []CardField `json:"fields"`
}

// ConvertResponse is the card view-model. Persisted is only true
// after the view-model has really been written to disk.
type ConvertResponse struct {
	Layout    string   `json:"layout"`
	Cards     []Card   `json:"cards"`
	Seq       int64    `json:"seq"`
	Persisted bool     `json:"persisted"`
	File      string   `json:"file"`
}

var errSimulated = errors.New("adapter conversion failed (simulated): layout unchanged, safe to retry")

func fieldValue(r Record, key string) string {
	switch key {
	case "name":
		return r.Name
	case "email":
		return r.Email
	case "role":
		return r.Role
	case "status":
		return r.Status
	case "updated":
		return r.Updated
	}
	return ""
}

// convert builds the card view-model from the table view-model.
// Records keep the order the client had (sorted order); fields inside
// each card follow column priority.
func convert(req ConvertRequest) ([]Card, error) {
	if req.Simulate == "fail" {
		return nil, errSimulated
	}
	byID := map[string]Record{}
	for _, r := range dataset() {
		byID[r.ID] = r
	}
	order := make([]string, 0, len(byID))
	for id := range byID {
		order = append(order, id)
	}
	sort.Strings(order)
	if req.SortKey != "" {
		dir := 1
		if req.SortDir == "desc" {
			dir = -1
		}
		sort.SliceStable(order, func(i, j int) bool {
			a := fieldValue(byID[order[i]], req.SortKey)
			b := fieldValue(byID[order[j]], req.SortKey)
			if a == b {
				return order[i] < order[j]
			}
			if dir < 0 {
				return a > b
			}
			return a < b
		})
	}
	selected := map[string]bool{}
	for _, id := range req.Selected {
		selected[id] = true
	}
	cols := columns()
	sort.SliceStable(cols, func(i, j int) bool { return cols[i].Priority < cols[j].Priority })
	cards := make([]Card, 0, len(order))
	for _, id := range order {
		r := byID[id]
		fields := make([]CardField, 0, len(cols)-1)
		for _, c := range cols {
			if c.Key == "name" {
				continue // name becomes the card title
			}
			fields = append(fields, CardField{Key: c.Key, Label: c.Label, Value: fieldValue(r, c.Key)})
		}
		cards = append(cards, Card{ID: id, Title: r.Name, Selected: selected[id], Fields: fields})
	}
	return cards, nil
}

// persist writes the view-model to disk and fsyncs it. The adapter
// only reports completion after this returns nil.
func persist(dir string, seq int64, resp ConvertResponse) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create data dir: %w", err)
	}
	name := filepath.Join(dir, fmt.Sprintf("adapter-%06d.json", seq))
	tmp := name + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return "", fmt.Errorf("open temp file: %w", err)
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(resp); err != nil {
		f.Close()
		os.Remove(tmp)
		return "", fmt.Errorf("encode: %w", err)
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return "", fmt.Errorf("fsync: %w", err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return "", fmt.Errorf("close: %w", err)
	}
	if err := os.Rename(tmp, name); err != nil {
		os.Remove(tmp)
		return "", fmt.Errorf("rename: %w", err)
	}
	resp.File = name
	return name, nil
}
