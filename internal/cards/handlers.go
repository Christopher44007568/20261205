package cards

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Handler wires the mock API to a Store and exposes an http.Handler.
type Handler struct {
	store *Store
	mux   *http.ServeMux
}

// NewHandler registers all container-card API routes.
func NewHandler(store *Store) *Handler {
	h := &Handler{store: store, mux: http.NewServeMux()}
	h.mux.HandleFunc("GET /api/health", h.handleHealth)
	h.mux.HandleFunc("GET /api/container-cards/targets", h.handleTargets)
	h.mux.HandleFunc("GET /api/container-cards", h.handleCards)
	h.mux.HandleFunc("POST /api/container-cards/refresh", h.handleRefresh)
	h.mux.HandleFunc("GET /api/card-image", h.handleCardImage)
	return h
}

// ServeHTTP adds the schema header and dispatches to the mux.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Container-Card-Schema", Schema)
	h.mux.ServeHTTP(w, r)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, ErrorResponse{Error: message, Status: "error"})
}

func (h *Handler) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"service": Schema,
		"status":  "ok",
		"time":    nowUTC().Format(time.RFC3339Nano),
	})
}

func (h *Handler) handleTargets(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, TargetsResponse{
		GeneratedAt: nowUTC().Format(time.RFC3339Nano),
		Policy:      policy(),
		Schema:      Schema,
		Selection:   nil,
		Status:      "ok",
		Targets:     h.store.Targets(),
	})
}

func (h *Handler) handleCards(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	targetID := strings.TrimSpace(query.Get("target"))
	if targetID == "" {
		writeError(w, http.StatusBadRequest, "target is required")
		return
	}
	target, ok := h.store.Target(targetID)
	if !ok {
		writeError(w, http.StatusNotFound, "unknown target: "+targetID)
		return
	}

	density := strings.TrimSpace(query.Get("density"))
	if density == "" {
		density = "comfortable"
	}
	if !ValidDensities[density] {
		writeError(w, http.StatusBadRequest, "density must be spacious, comfortable or dense")
		return
	}

	delayMS, _ := strconv.Atoi(query.Get("delay_ms"))
	Delay(delayMS)

	revision := h.store.Revision(targetID)
	response := CardResponse{
		Status:      "ok",
		Schema:      Schema,
		RequestID:   h.store.NextRequestID(),
		GeneratedAt: nowUTC().Format(time.RFC3339Nano),
		Context: Context{
			TargetID: targetID,
			Layout:   "auto",
			Density:  density,
		},
		Target:       target,
		Structure:    pageStructure(),
		LayoutPolicy: policy(),
		RecordLock: RecordLock{
			State:     "snapshot-locked",
			TargetID:  targetID,
			Revision:  revision,
			Immutable: true,
		},
		Selection: nil,
		Cards:     h.store.CardsFor(targetID),
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *Handler) handleRefresh(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Target string `json:"target"`
	}
	if r.Body != nil {
		decoder := json.NewDecoder(r.Body)
		if err := decoder.Decode(&body); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "invalid refresh body")
			return
		}
	}
	targetID := strings.TrimSpace(body.Target)
	if _, ok := h.store.Target(targetID); !ok {
		writeError(w, http.StatusNotFound, "unknown target: "+targetID)
		return
	}
	revision := h.store.BumpRevision(targetID)
	writeJSON(w, http.StatusOK, RefreshResponse{
		Status:   "ok",
		Target:   targetID,
		Revision: revision,
		RecordLock: RecordLock{
			State:     "snapshot-locked",
			TargetID:  targetID,
			Revision:  revision,
			Immutable: true,
		},
	})
}

func (h *Handler) handleCardImage(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	targetID := strings.TrimSpace(query.Get("target"))
	cardID := strings.TrimSpace(query.Get("id"))
	_, ok := h.store.Target(targetID)
	if !ok {
		writeError(w, http.StatusNotFound, "card image not found")
		return
	}
	card, found := h.store.FindCard(targetID, cardID)
	if !found {
		writeError(w, http.StatusNotFound, "card image not found")
		return
	}
	width, _ := strconv.Atoi(query.Get("width"))
	height, _ := strconv.Atoi(query.Get("height"))
	delayMS, _ := strconv.Atoi(query.Get("delay_ms"))
	Delay(delayMS)

	svg := RenderCardSVG(card, width, height)
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=60")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(svg)
}
