package server

import (
	"net/http"

	"readingreturn/rrm"
)

func (s *Server) saveProgress(w http.ResponseWriter, r *http.Request) {
	var anchor rrm.TextAnchor
	if !decode(w, r, &anchor) {
		return
	}
	prog, err := s.Manager.SaveProgress(
		r.PathValue("bookID"), r.PathValue("chapterID"), anchor)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, prog)
}

func (s *Server) listProgress(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"progress": s.Manager.ListProgress()})
}

func (s *Server) dismissProgress(w http.ResponseWriter, r *http.Request) {
	if err := s.Manager.DismissProgress(r.PathValue("chapterID")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"chapterId": r.PathValue("chapterID"), "status": "dismissed",
	})
}
