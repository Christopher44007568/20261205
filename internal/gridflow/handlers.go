package gridflow

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Handler exposes the Grid 区域流程 proxy over HTTP.
type Handler struct {
	proxy *Proxy
	mux   *http.ServeMux
}

// NewHandler registers the flow routes (canonical + stable aliases).
func NewHandler(proxy *Proxy) *Handler {
	if proxy == nil {
		proxy = NewProxy()
	}
	h := &Handler{proxy: proxy, mux: http.NewServeMux()}

	register := func(pattern string, fn http.HandlerFunc) {
		h.mux.HandleFunc(pattern, fn)
	}

	register("GET /api/grid-flow/health", h.handleHealth)
	register("GET /api/grid-flow/state", h.handleState)
	register("POST /api/grid-flow/failure", h.handleFailureSwitch)
	register("GET /api/grid-flow/rounds", h.handleRounds)
	register("GET /api/grid-flow/round", h.handleRound)

	// Stable aliases for the same Grid 区域流程 contract.
	for _, prefix := range []string{
		"/api/grid-area-flow",
		"/api/grid-region-flow",
		"/api/grid/flow",
	} {
		register("GET "+prefix+"/health", h.handleHealth)
		register("GET "+prefix+"/state", h.handleState)
		register("POST "+prefix+"/failure", h.handleFailureSwitch)
		register("GET "+prefix+"/rounds", h.handleRounds)
		register("GET "+prefix+"/round", h.handleRound)
	}
	register("GET /api/grid/round", h.handleRound)
	register("GET /api/grid/state", h.handleState)

	return h
}

// ServeHTTP adds correlation headers and the schema header.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Grid-Flow-Schema", Schema)
	h.mux.ServeHTTP(w, r)
}

func writeEnvelope(w http.ResponseWriter, status int, env Envelope) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if env.Meta.RequestID != "" {
		w.Header().Set("X-Grid-Flow-Request-Id", env.Meta.RequestID)
		w.Header().Set("X-Request-Id", env.Meta.RequestID)
	}
	w.Header().Set("X-Grid-Flow-Id", FlowID)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(env)
}

func writeSimpleError(w http.ResponseWriter, status int, code, message string) {
	writeEnvelope(w, status, Envelope{
		Status: "error", Schema: Schema,
		Meta:  Meta{FlowID: FlowID, GeneratedAt: nowUTC()},
		Error: &FailureBody{Code: code, Message: message, Retryable: false},
	})
}

func (h *Handler) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeEnvelope(w, http.StatusOK, Envelope{
		Status: "ok", Schema: Schema,
		Meta: Meta{FlowID: FlowID, GeneratedAt: nowUTC(), Mode: h.proxy.FailureMode()},
	})
}

func (h *Handler) handleState(w http.ResponseWriter, _ *http.Request) {
	rounds := SeedRounds()
	infos := make([]RoundInfo, 0, len(rounds))
	for _, r := range rounds {
		infos = append(infos, RoundInfo{Round: r.Round, ID: r.ID, Title: r.Title})
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(StateResponse{
		Status: "ok", Schema: Schema, FlowID: FlowID,
		FailureMode: h.proxy.FailureMode(), RequestCount: h.proxy.RequestCount(),
		RoundCount: len(rounds), Rounds: infos, ServerTime: nowUTC(),
	})
}

func (h *Handler) handleRounds(w http.ResponseWriter, _ *http.Request) {
	rounds := SeedRounds()
	writeEnvelope(w, http.StatusOK, Envelope{
		Status: "ok", Schema: Schema,
		Meta:   Meta{FlowID: FlowID, GeneratedAt: nowUTC(), Upstream: "seed-round-provider"},
		Rounds: rounds,
	})
}

func (h *Handler) handleFailureSwitch(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mode string `json:"mode"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	mode := strings.TrimSpace(body.Mode)
	if mode == "" {
		mode = strings.TrimSpace(r.URL.Query().Get("mode"))
	}
	mode = NormalizeFailureMode(mode)
	if mode != ModeNone {
		if _, ok := FailureModeSpecFor(mode); !ok {
			writeSimpleError(w, http.StatusBadRequest, "GRID_FLOW_UNKNOWN_MODE", "未知故障模式: "+mode)
			return
		}
	}
	if err := h.proxy.SetFailureMode(mode); err != nil {
		writeSimpleError(w, http.StatusBadRequest, "GRID_FLOW_UNKNOWN_MODE", err.Error())
		return
	}
	h.handleState(w, r)
}

func (h *Handler) handleRound(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	round, _ := strconv.Atoi(strings.TrimSpace(query.Get("round")))
	if round <= 0 {
		round = 1
	}
	failMode := strings.TrimSpace(query.Get("fail"))
	delayMS, _ := strconv.Atoi(strings.TrimSpace(query.Get("delay_ms")))
	if delayMS < 0 {
		delayMS = 0
	}
	if delayMS > 5000 {
		delayMS = 5000
	}

	result := h.proxy.FetchRound(r.Context(), round, failMode, time.Duration(delayMS)*time.Millisecond)
	env := Envelope{
		Status: "ok", Schema: Schema, Meta: result.Meta,
	}
	if result.Failure != nil {
		env.Status = "error"
		env.Error = result.Failure
		writeEnvelope(w, result.HTTPStatus, env)
		return
	}
	env.Round = result.Round
	writeEnvelope(w, http.StatusOK, env)
}
