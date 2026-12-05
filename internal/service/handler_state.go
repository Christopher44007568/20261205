package service

import (
	"net/http"

	"treetable/internal/treetbl"
)

// nodeState reports the effective selection state of any node, including
// nodes hidden behind collapsed branches or an active filter.
func (h *Handler) nodeState(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	h.readView(func() {
		if !h.Store.Tree.Has(id) {
			h.guardedFail(w, r, "node.state", treetbl.ErrNotFound)
			return
		}
		h.guardedRespond(w, r, "node.state", http.StatusOK, map[string]any{
			"id":        id,
			"state":     h.Store.Selection.State(h.Store.Tree, id),
			"isChecked": h.Store.Selection.IsChecked(h.Store.Tree, id),
		})
	})
}
