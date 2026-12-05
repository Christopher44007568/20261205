package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"termbench/internal/service"
	"termbench/internal/store"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

// Routes 注册全部 REST 路由（Go 1.22+ 方法路由）。
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", h.health)
	mux.HandleFunc("GET /api/meta", h.meta)
	mux.HandleFunc("GET /api/conflicts", h.listConflicts)
	mux.HandleFunc("GET /api/concepts/{id}", h.getConcept)
	mux.HandleFunc("POST /api/concepts/{id}/decide", h.decide)
	mux.HandleFunc("POST /api/concepts/{id}/withdraw", h.withdraw)
	mux.HandleFunc("POST /api/concepts/{id}/adoptions", h.applyAdoption)
	mux.HandleFunc("PUT /api/concepts/{id}/module-terms", h.upsertTerm)
	mux.HandleFunc("POST /api/concepts/{id}/candidates", h.addCandidate)
	mux.HandleFunc("GET /api/samples", h.querySamples)
	return mux
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) meta(w http.ResponseWriter, _ *http.Request) {
	meta := h.svc.Store().FilterMeta()
	meta["pipelineSteps"] = service.Steps()
	writeJSON(w, http.StatusOK, meta)
}

func (h *Handler) listConflicts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	groups := h.svc.Store().ListGroups(store.GroupFilter{
		Domain:   q.Get("domain"),
		Language: q.Get("language"),
		Status:   store.ConceptStatus(q.Get("status")),
		Keyword:  q.Get("keyword"),
	})
	writeJSON(w, http.StatusOK, map[string]any{"items": groups})
}

func (h *Handler) getConcept(w http.ResponseWriter, r *http.Request) {
	detail, err := h.svc.Store().GetConceptDetail(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

type decideBody struct {
	CandidateID string `json:"candidateId"`
	Operator    string `json:"operator"`
	Reason      string `json:"reason"`
	FailStep    string `json:"failStep"`
}

func (h *Handler) decide(w http.ResponseWriter, r *http.Request) {
	var body decideBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON", "")
		return
	}
	if body.Operator == "" || body.Reason == "" || body.CandidateID == "" {
		writeError(w, http.StatusBadRequest, "operator、reason、candidateId 均为必填", "")
		return
	}
	arb, err := h.svc.Decide(service.DecideRequest{
		ConceptID:   r.PathValue("id"),
		CandidateID: body.CandidateID,
		Operator:    body.Operator,
		Reason:      body.Reason,
		FailStep:    body.FailStep,
	})
	if err != nil {
		var stepErr *service.ErrStepFailed
		if errors.As(err, &stepErr) {
			// 失败明确返回 422，并带回失败步骤；响应体不含伪造成果。
			writeError(w, http.StatusUnprocessableEntity, stepErr.Error(), stepErr.Step)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error(), "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"arbitration": arb, "steps": service.Steps()})
}

type withdrawBody struct {
	Operator string `json:"operator"`
	Reason   string `json:"reason"`
}

func (h *Handler) withdraw(w http.ResponseWriter, r *http.Request) {
	var body withdrawBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON", "")
		return
	}
	arb, err := h.svc.Store().WithdrawArbitration(r.PathValue("id"), body.Operator, body.Reason)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"arbitration": arb})
}

type adoptBody struct {
	Module   string `json:"module"`
	Operator string `json:"operator"`
}

func (h *Handler) applyAdoption(w http.ResponseWriter, r *http.Request) {
	var body adoptBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON", "")
		return
	}
	ad, err := h.svc.Store().ApplyAdoption(r.PathValue("id"), body.Module, body.Operator)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"adoption": ad})
}

func (h *Handler) upsertTerm(w http.ResponseWriter, r *http.Request) {
	var term store.ModuleTerm
	if err := json.NewDecoder(r.Body).Decode(&term); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON", "")
		return
	}
	term.ConceptID = r.PathValue("id")
	saved, err := h.svc.Store().UpsertModuleTerm(term)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"moduleTerm": saved})
}

func (h *Handler) addCandidate(w http.ResponseWriter, r *http.Request) {
	var cand store.Candidate
	if err := json.NewDecoder(r.Body).Decode(&cand); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON", "")
		return
	}
	cand.ConceptID = r.PathValue("id")
	saved, err := h.svc.Store().AddCandidate(cand)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"candidate": saved})
}

func (h *Handler) querySamples(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	bizID := q.Get("bizId")
	if bizID == "" {
		writeError(w, http.StatusBadRequest, "bizId 为必填业务标识", "")
		return
	}
	samples := h.svc.Store().QuerySamples(bizID, q.Get("scenario"))
	writeJSON(w, http.StatusOK, map[string]any{"bizId": bizID, "scenario": q.Get("scenario"), "items": samples})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg, failedStep string) {
	writeJSON(w, status, map[string]any{
		"ok":         false,
		"error":      msg,
		"failedStep": failedStep,
	})
}

func writeStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error(), "")
	case errors.Is(err, store.ErrConflict), errors.Is(err, store.ErrAlreadyDecided):
		writeError(w, http.StatusConflict, err.Error(), "")
	default:
		writeError(w, http.StatusBadRequest, err.Error(), "")
	}
}
