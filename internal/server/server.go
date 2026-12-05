package server

import (
	"encoding/json"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"bidiform/internal/layout"
	"bidiform/internal/store"
)

type Server struct {
	store *store.Store
	mux   *http.ServeMux
}

func New(webDir string) *Server {
	st := store.New()
	for _, snap := range store.SeedSnapshots() {
		st.SaveSnapshot(snap)
	}
	s := &Server{store: st, mux: http.NewServeMux()}
	s.routes(webDir)
	return s
}

func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) routes(webDir string) {
	s.mux.Handle("GET /api/records", s.handleList())
	s.mux.Handle("GET /api/records/{businessNo}", s.handleRecord())
	s.mux.Handle("PUT /api/records/{businessNo}/snapshot", s.handleSave())
	s.mux.Handle("POST /api/records/{businessNo}/validate", s.handleValidate())
	s.mux.Handle("GET /api/diff", s.handleDiff())
	s.mux.Handle("/", http.FileServer(http.Dir(webDir)))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("encode: %v", err)
	}
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) handleList() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		nos := s.store.ListBusinessNos()
		items := make([]map[string]string, 0, len(nos))
		for _, no := range nos {
			sc, err := s.store.Schema(no)
			if err != nil {
				continue
			}
			items = append(items, map[string]string{"businessNo": no, "title": sc.Title})
		}
		writeJSON(w, http.StatusOK, items)
	}
}

type recordResponse struct {
	Schema   store.FormSchema `json:"schema"`
	Snapshot *store.Snapshot  `json:"snapshot"`
	TabOrder []layout.TabItem `json:"tabOrder"`
}

func (s *Server) handleRecord() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		no := r.PathValue("businessNo")
		sc, err := s.store.Schema(no)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		resp := recordResponse{Schema: sc, TabOrder: layout.TabOrder(sc)}
		if snap, ok := s.store.GetSnapshot(no); ok {
			cp := snap
			resp.Snapshot = &cp
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func (s *Server) handleSave() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		no := r.PathValue("businessNo")
		if _, err := s.store.Schema(no); err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		var snap store.Snapshot
		if err := json.NewDecoder(r.Body).Decode(&snap); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json: "+err.Error())
			return
		}
		snap.BusinessNo = no
		snap.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		s.store.SaveSnapshot(snap)
		writeJSON(w, http.StatusOK, snap)
	}
}

var emailRe = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

type validateRequest struct {
	Values map[string]string `json:"values"`
}

func (s *Server) handleValidate() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		no := r.PathValue("businessNo")
		sc, err := s.store.Schema(no)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		var req validateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json: "+err.Error())
			return
		}
		errors := map[string]string{}
		for _, f := range sc.Fields {
			val := strings.TrimSpace(req.Values[f.ID])
			if f.Required && val == "" {
				errors[f.ID] = "هذا الحقل مطلوب / this field is required"
				continue
			}
			if f.Type == "email" && val != "" && !emailRe.MatchString(val) {
				errors[f.ID] = "صيغة البريد غير صحيحة / invalid email format"
			}
			if f.MinLen > 0 && len(val) < f.MinLen {
				errors[f.ID] = "القيمة قصيرة جداً / value too short"
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"errors": errors})
	}
}

func (s *Server) handleDiff() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		fromNo := r.URL.Query().Get("from")
		toNo := r.URL.Query().Get("to")
		from, err := s.store.Schema(fromNo)
		if err != nil {
			writeErr(w, http.StatusNotFound, "from: "+err.Error())
			return
		}
		to, err := s.store.Schema(toNo)
		if err != nil {
			writeErr(w, http.StatusNotFound, "to: "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"from":  from.BusinessNo,
			"to":    to.BusinessNo,
			"items": layout.DiffSchemas(from, to),
		})
	}
}
