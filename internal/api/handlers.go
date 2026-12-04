package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"mqbuilder/internal/mediaquery"
	"mqbuilder/internal/store"
)

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	bizID := r.URL.Query().Get("bizId")
	if bizID == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "bizId query parameter is required")
		return
	}
	history, err := s.Store.History(bizID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "no history for business id "+bizID)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"history": history})
}

type publishRequest struct {
	BizID      string            `json:"bizId"`
	Components []store.Component `json:"components"`
}

func (s *Server) handlePublishRevision(w http.ResponseWriter, r *http.Request) {
	var req publishRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.BizID == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "bizId and components are required")
		return
	}
	sample := s.Store.Publish(req.BizID, req.Components)
	writeJSON(w, http.StatusCreated, map[string]any{"sample": sample})
}

type validateRequest struct {
	Query string `json:"query"`
}

// handleValidate runs the final syntax check before saving.
func (s *Server) handleValidate(w http.ResponseWriter, r *http.Request) {
	var req validateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	group, err := mediaquery.Parse(req.Query)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_syntax", err.Error())
		return
	}
	normalized := group.Normalize()
	writeJSON(w, http.StatusOK, map[string]any{
		"valid":     true,
		"canonical": normalized.String(),
		"conflicts": normalized.Conflicts(),
	})
}

type confirmRequest struct {
	BizID       string `json:"bizId"`
	ComponentID string `json:"componentId"`
	Query       string `json:"query"`
	Label       string `json:"label"`
}

func (s *Server) handleConfirm(w http.ResponseWriter, r *http.Request) {
	var req confirmRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil ||
		req.BizID == "" || req.ComponentID == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "bizId and componentId are required")
		return
	}
	// 保存前验证最终查询语法。
	if _, err := mediaquery.Parse(req.Query); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_syntax",
			"cannot confirm: query syntax invalid: "+err.Error())
		return
	}
	sel, err := s.Store.Confirm(store.ConfirmedSelection{
		BizID:       req.BizID,
		ComponentID: req.ComponentID,
		Query:       req.Query,
		Label:       req.Label,
	})
	if err != nil {
		// 已确认的选择不能被反向改写。
		writeError(w, http.StatusConflict, "selection_locked", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"selection": sel})
}

func (s *Server) handleListSelections(w http.ResponseWriter, r *http.Request) {
	bizID := r.URL.Query().Get("bizId")
	writeJSON(w, http.StatusOK, map[string]any{"selections": s.Store.SelectionsFor(bizID)})
}

func (s *Server) handleRelease(w http.ResponseWriter, r *http.Request) {
	bizID := r.PathValue("bizId")
	componentID := r.PathValue("componentId")
	if !s.Store.Release(bizID, componentID) {
		writeError(w, http.StatusNotFound, "not_found", "no confirmed selection to release")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"released": true})
}
