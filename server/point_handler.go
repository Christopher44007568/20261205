package server

import (
	"net/http"

	"readingreturn/rrm"
)

type createPointRequest struct {
	Source  rrm.SourceTag  `json:"source"`
	Ref     string         `json:"ref"`
	Chapter string         `json:"chapterId"`
	Anchor  rrm.TextAnchor `json:"anchor"`
}

func (s *Server) createPoint(w http.ResponseWriter, r *http.Request) {
	var req createPointRequest
	if !decode(w, r, &req) {
		return
	}
	point, err := s.Manager.CreateReturnPoint(rrm.CreatePointInput{
		BookID:  r.PathValue("bookID"),
		Source:  req.Source,
		Ref:     req.Ref,
		Chapter: req.Chapter,
		Anchor:  req.Anchor,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, point)
}

func (s *Server) listPoints(w http.ResponseWriter, r *http.Request) {
	var statuses []rrm.PointStatus
	for _, raw := range r.URL.Query()["status"] {
		statuses = append(statuses, rrm.PointStatus(raw))
	}
	writeJSON(w, http.StatusOK, map[string]any{"points": s.Manager.ListPoints(statuses...)})
}

func (s *Server) getPoint(w http.ResponseWriter, r *http.Request) {
	point, err := s.Manager.GetPoint(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, point)
}

func (s *Server) consumePoint(w http.ResponseWriter, r *http.Request) {
	point, err := s.Manager.ConsumeReturnPoint(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, point)
}

func (s *Server) dismissPoint(w http.ResponseWriter, r *http.Request) {
	if err := s.Manager.DismissPoint(r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": r.PathValue("id"), "status": string(rrm.StatusDismissed)})
}

func (s *Server) clearInvalid(w http.ResponseWriter, _ *http.Request) {
	removed := s.Manager.ClearInvalidPoints()
	writeJSON(w, http.StatusOK, map[string]any{"cleared": removed})
}
