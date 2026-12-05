package server

import "net/http"

func (s *Server) buildBundle(w http.ResponseWriter, r *http.Request) {
	snap, err := s.Manager.BuildRestoreBundle(r.PathValue("bookID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) getSnapshot(w http.ResponseWriter, r *http.Request) {
	snap, err := s.Manager.GetSnapshot(r.PathValue("snapshotID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) markVisible(w http.ResponseWriter, r *http.Request) {
	snap, err := s.Manager.MarkVisible(r.PathValue("snapshotID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) restoreItem(w http.ResponseWriter, r *http.Request) {
	snap, err := s.Manager.RestoreItem(r.PathValue("snapshotID"), r.PathValue("itemID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) dismissItem(w http.ResponseWriter, r *http.Request) {
	snap, err := s.Manager.DismissItem(r.PathValue("snapshotID"), r.PathValue("itemID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) closeBundle(w http.ResponseWriter, r *http.Request) {
	snap, err := s.Manager.CloseBundle(r.PathValue("snapshotID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}
