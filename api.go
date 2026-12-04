package main

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

func handleGallery(w http.ResponseWriter, r *http.Request) {
	direction, ok := readDirection(w, r)
	if !ok {
		return
	}
	if delay := clampDelay(r.URL.Query().Get("delay_ms")); delay > 0 {
		time.Sleep(time.Duration(delay) * time.Millisecond)
	}

	sample := buildSample(direction)
	w.Header().Set("ETag", `"`+sample.Fingerprint+`"`)
	w.Header().Set("X-Sample-Revision", sample.Revision)
	w.Header().Set("X-Sample-Fingerprint", sample.Fingerprint)
	writeJSON(w, http.StatusOK, sample)
}

func handleReconcile(w http.ResponseWriter, r *http.Request) {
	direction, ok := readDirection(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	selectedID := query.Get("selectedTaskId")
	treeSelected := query.Get("selectedNodeId")
	date := query.Get("date")
	page, _ := strconv.Atoi(query.Get("page"))
	expanded := compactStrings(strings.Split(query.Get("expandedNodeIds"), ","))

	sample := buildSample(direction)
	checked := ReconcileRequest{
		Direction: direction, SelectedID: selectedID, Page: page,
		Date: date, Expanded: expanded, TreeSelected: treeSelected,
	}
	result := ReconcileResult{
		OK: true, SampleID: sample.SampleID, Revision: sample.Revision,
		Direction: direction, Fingerprint: sample.Fingerprint,
		Checked: checked, Order: sample.Order,
		Accessible: sample.Accessible, Shortcuts: sample.Shortcuts,
	}
	if difference := validateCheckpoint(sample, checked); difference != "" {
		result.OK = false
		result.Difference = difference
	}

	if delay := clampDelay(query.Get("delay_ms")); delay > 0 {
		time.Sleep(time.Duration(delay) * time.Millisecond)
	}
	w.Header().Set("ETag", `"`+sample.Fingerprint+`"`)
	w.Header().Set("X-Sample-Revision", sample.Revision)
	w.Header().Set("X-Sample-Fingerprint", sample.Fingerprint)
	writeJSON(w, http.StatusOK, result)
}

func readDirection(w http.ResponseWriter, r *http.Request) (string, bool) {
	direction := r.URL.Query().Get("direction")
	if direction == "" {
		direction = "ltr"
	}
	if direction != "ltr" && direction != "rtl" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "direction must be ltr or rtl",
		})
		return "", false
	}
	return direction, true
}

func validateCheckpoint(sample GallerySample, checked ReconcileRequest) string {
	if checked.Page < 1 || checked.Page > len(sample.Pages) {
		return "page out of range"
	}
	if !contains(sample.Order["tasks"], checked.SelectedID) {
		return "selected task not found"
	}
	if !contains(sample.Order["calendar"], checked.Date) && checked.Date != "2026-12-05" {
		return "date outside sample range"
	}
	if checked.TreeSelected != "" && !treeContains(sample.Tree, checked.TreeSelected) {
		return "selected tree node not found"
	}
	for _, id := range checked.Expanded {
		if !treeContains(sample.Tree, id) {
			return "expanded tree node not found: " + id
		}
	}
	return ""
}

func treeContains(nodes []TreeNode, id string) bool {
	for _, node := range nodes {
		if node.ID == id || treeContains(node.Children, id) {
			return true
		}
	}
	return false
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func compactStrings(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func clampDelay(raw string) int {
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0
	}
	if value > 3000 {
		return 3000
	}
	return value
}
