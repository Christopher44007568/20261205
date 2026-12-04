package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

func validColor(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" || len(v) > 64 {
		return false
	}
	// 接受 #rgb/#rrggbb/#rrggbbaa 与 rgb()/rgba() 形式，其余拒绝。
	if strings.HasPrefix(v, "#") {
		n := len(v) - 1
		if n != 3 && n != 6 && n != 8 {
			return false
		}
		for _, c := range v[1:] {
			if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F') {
				return false
			}
		}
		return true
	}
	return strings.HasPrefix(v, "rgb(") || strings.HasPrefix(v, "rgba(")
}

func validTheme(t Theme) bool {
	return validColor(t.Foreground) && validColor(t.Background) &&
		validColor(t.Border) && validColor(t.FocusOutline)
}

func (s *Server) handleTheme(w http.ResponseWriter, r *http.Request) {
	id := mustIdentity(r)
	if id.OwnerID == "" {
		writeErr(w, http.StatusBadRequest, id, "missing X-Owner-Id")
		return
	}
	switch r.Method {
	case http.MethodGet:
		t, ok := s.store.getTheme(id.OwnerID)
		if !ok {
			writeErr(w, http.StatusNotFound, id, "no theme for owner")
			return
		}
		writeJSON(w, http.StatusOK, id, t)
	case http.MethodPut:
		var t Theme
		if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
			writeErr(w, http.StatusBadRequest, id, "invalid json: "+err.Error())
			return
		}
		if !validTheme(t) {
			writeErr(w, http.StatusUnprocessableEntity, id, "invalid theme colors")
			return
		}
		if err := s.store.putTheme(id.OwnerID, t); err != nil {
			writeErr(w, http.StatusInternalServerError, id, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, id, t)
	default:
		writeErr(w, http.StatusMethodNotAllowed, id, "method not allowed")
	}
}

func (s *Server) handleDraft(w http.ResponseWriter, r *http.Request) {
	id := mustIdentity(r)
	if id.OwnerID == "" {
		writeErr(w, http.StatusBadRequest, id, "missing X-Owner-Id")
		return
	}
	switch r.Method {
	case http.MethodGet:
		d, ok := s.store.getDraft(id.OwnerID)
		if !ok {
			writeErr(w, http.StatusNotFound, id, "no draft for owner")
			return
		}
		writeJSON(w, http.StatusOK, id, d)
	case http.MethodPut:
		var d Draft
		if err := json.NewDecoder(r.Body).Decode(&d); err != nil {
			writeErr(w, http.StatusBadRequest, id, "invalid json: "+err.Error())
			return
		}
		// 草稿归属以请求身份为准，防止草稿被写到别人名下。
		d.OwnerID = id.OwnerID
		d.UpdatedAt = time.Now().UnixMilli()
		if !validTheme(d.Theme) {
			writeErr(w, http.StatusUnprocessableEntity, id, "invalid draft colors")
			return
		}
		if err := s.store.putDraft(d); err != nil {
			writeErr(w, http.StatusInternalServerError, id, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, id, d)
	case http.MethodDelete:
		if err := s.store.deleteDraft(id.OwnerID); err != nil {
			writeErr(w, http.StatusInternalServerError, id, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, id, map[string]bool{"deleted": true})
	default:
		writeErr(w, http.StatusMethodNotAllowed, id, "method not allowed")
	}
}
