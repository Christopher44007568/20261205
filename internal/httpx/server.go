package httpx

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"time"

	"uid5-0030/internal/model"
	"uid5-0030/internal/region"
	"uid5-0030/internal/simulator"
)

// Server wires the API and the embedded static web client.
type Server struct {
	validator *Validator
	web       fs.FS
	delay     time.Duration
}

func NewServer(web embed.FS) *Server {
	sub, err := fs.Sub(web, "web")
	if err != nil {
		panic(err)
	}
	return &Server{validator: NewValidator(), web: sub, delay: 350 * time.Millisecond}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/regions", s.handleRegions)
	mux.HandleFunc("GET /api/sample", s.handleSample)
	mux.HandleFunc("POST /api/validate", s.handleValidate)
	mux.Handle("GET /", http.FileServer(http.FS(s.web)))
	return logging(mux)
}

func (s *Server) handleRegions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"regions": region.Catalog()})
}

// handleSample honors r.Context(): a client cancel aborts generation and the
// response is explicitly marked canceled instead of returning fake data.
func (s *Server) handleSample(w http.ResponseWriter, r *http.Request) {
	regionCode := r.URL.Query().Get("region")
	seed := r.URL.Query().Get("seed")
	if _, err := region.ByCode(regionCode); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	// Simulated data-source latency; a canceled request unblocks immediately,
	// so each sample request can be canceled independently.
	timer := time.NewTimer(s.delay)
	defer timer.Stop()
	select {
	case <-r.Context().Done():
		writeJSON(w, 499, model.SampleResult{Region: regionCode, Cancelled: true})
		return
	case <-timer.C:
	}

	result, err := simulator.Generate(r.Context(), regionCode, seed)
	if err != nil {
		status := http.StatusInternalServerError
		if r.Context().Err() != nil {
			status = 499 // client closed request
			result.Cancelled = true
		}
		writeJSON(w, status, result)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleValidate(w http.ResponseWriter, r *http.Request) {
	var req model.ValidateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	writeJSON(w, http.StatusOK, s.validator.Validate(req.Region, req.Values))
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
