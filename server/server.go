package server

import (
	"encoding/json"
	"log"
	"net/http"
)

type corpusResponse struct {
	Version    string      `json:"version"`
	Paragraphs []Paragraph `json:"paragraphs"`
}

// NewMux builds the HTTP mux. The API is intentionally dumb: it only returns
// test paragraphs and language tags. Editing, caret and clipboard handling
// never round-trip through the server.
func NewMux(staticDir string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/paragraphs", handleParagraphs)
	mux.HandleFunc("GET /api/health", handleHealth)
	if staticDir != "" {
		mux.Handle("GET /", http.FileServer(http.Dir(staticDir)))
	}
	return logging(mux)
}

func handleParagraphs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, corpusResponse{
		Version:    "2026-12-05",
		Paragraphs: Corpus(),
	})
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		log.Printf("write json: %v", err)
	}
}

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("%s %s", r.Method, r.URL.Path)
		next.ServeHTTP(w, r)
	})
}

// ListenAndServe starts the HTTP server with the given static directory.
func ListenAndServe(addr, staticDir string) error {
	return http.ListenAndServe(addr, NewMux(staticDir))
}
