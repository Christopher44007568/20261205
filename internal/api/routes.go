package api

import (
	"net/http"

	"multilang-compare/internal/session"
)

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/sessions", h.createSession)
	mux.HandleFunc("GET /api/sessions/{id}", h.getStatus)
	mux.HandleFunc("POST /api/sessions/{id}/compare", h.compare)
	mux.HandleFunc("POST /api/sessions/{id}/retry", h.retry)
	mux.HandleFunc("POST /api/sessions/{id}/base", h.setBase)
	mux.HandleFunc("POST /api/sessions/{id}/keys", h.patchKey)
	mux.HandleFunc("POST /api/sessions/{id}/hidden", h.setHidden)
	mux.HandleFunc("POST /api/sessions/{id}/directions", h.setDirection)
	mux.HandleFunc("POST /api/sessions/{id}/checkpoints", h.createCheckpoint)
	mux.HandleFunc("GET /api/sessions/{id}/checkpoints", h.listCheckpoints)
	mux.HandleFunc("POST /api/sessions/{id}/restore", h.restore)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		h.write(w, http.StatusOK, Envelope{OK: true})
	})
	return mux
}

func (h *Handler) session(w http.ResponseWriter, r *http.Request) *session.Session {
	sess, err := h.Store.Get(r.PathValue("id"))
	if err != nil {
		h.writeError(w, http.StatusNotFound, "not-found", err.Error(), nil)
		return nil
	}
	return sess
}

func sourceOf(r *http.Request) string {
	if source := r.Header.Get("X-Entry-Source"); source != "" {
		return source
	}
	return "web"
}

type createReq struct {
	Source        string                `json:"source"`
	BaseLocale    string                `json:"baseLocale"`
	Locales       []localeBundlePayload `json:"locales"`
	Terms         []termPayload         `json:"terms"`
	HiddenLocales []string              `json:"hiddenLocales"`
	LengthWarnPct int                   `json:"lengthWarnPct"`
}

type localeBundlePayload struct {
	Locale string            `json:"locale"`
	Name   string            `json:"name"`
	RTL    bool              `json:"rtl"`
	Items  map[string]string `json:"items"`
}

type termPayload struct {
	ID            string            `json:"id"`
	Source        string            `json:"source"`
	Translations  map[string]string `json:"translations"`
	CaseSensitive bool              `json:"caseSensitive"`
}

func (h *Handler) createSession(w http.ResponseWriter, r *http.Request) {
	var req createReq
	if !decode(w, r, &req) {
		return
	}
	input := session.CreateInput{
		BaseLocale:    req.BaseLocale,
		HiddenLocales: req.HiddenLocales,
		LengthWarnPct: req.LengthWarnPct,
		Locales:       make([]localeBundle, len(req.Locales)),
	}
	for i, bundle := range req.Locales {
		input.Locales[i] = localeBundle{
			Locale: bundle.Locale, Name: bundle.Name, RTL: bundle.RTL, Items: bundle.Items,
		}
	}
	for _, term := range req.Terms {
		input.Terms = append(input.Terms, termFromPayload(term))
	}
	source := orDefault(req.Source, sourceOf(r))
	sess, resp, entryID, err := h.Store.Create(input, source)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid-request", err.Error(), nil)
		return
	}
	h.writeData(w, sess, source, entryID, resp)
}

func (h *Handler) compare(w http.ResponseWriter, r *http.Request) {
	sess := h.session(w, r)
	if sess == nil {
		return
	}
	source := sourceOf(r)
	resp, entryID, _ := sess.Compare(source)
	h.writeData(w, sess, source, entryID, resp)
}

func (h *Handler) retry(w http.ResponseWriter, r *http.Request) {
	sess := h.session(w, r)
	if sess == nil {
		return
	}
	resp, entryID, _, err := sess.Retry()
	if err != nil {
		h.writeError(w, http.StatusConflict, "retry-unavailable", err.Error(), sess)
		return
	}
	h.writeData(w, sess, sourceOf(r), entryID, resp)
}

type baseReq struct {
	BaseLocale string `json:"baseLocale"`
}

func (h *Handler) setBase(w http.ResponseWriter, r *http.Request) {
	sess := h.session(w, r)
	if sess == nil {
		return
	}
	var req baseReq
	if !decode(w, r, &req) {
		return
	}
	source := sourceOf(r)
	resp, entryID, err := sess.SetBase(req.BaseLocale, source)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid-base", err.Error(), sess)
		return
	}
	h.writeData(w, sess, source, entryID, resp)
}

type patchReq struct {
	Locale string `json:"locale"`
	Key    string `json:"key"`
	Value  string `json:"value"`
}

func (h *Handler) patchKey(w http.ResponseWriter, r *http.Request) {
	sess := h.session(w, r)
	if sess == nil {
		return
	}
	var req patchReq
	if !decode(w, r, &req) {
		return
	}
	source := sourceOf(r)
	resp, entryID, err := sess.PatchKey(req.Locale, req.Key, req.Value, source)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "patch-failed", err.Error(), sess)
		return
	}
	h.writeData(w, sess, source, entryID, resp)
}

type hiddenReq struct {
	HiddenLocales []string `json:"hiddenLocales"`
}

func (h *Handler) setHidden(w http.ResponseWriter, r *http.Request) {
	sess := h.session(w, r)
	if sess == nil {
		return
	}
	var req hiddenReq
	if !decode(w, r, &req) {
		return
	}
	hidden, _ := sess.SetHidden(req.HiddenLocales, sourceOf(r))
	source := sourceOf(r)
	resp, entryID, _ := sess.Compare(source)
	h.writeData(w, sess, source, entryID, map[string]any{
		"hiddenLocales": hidden,
		"compare":       resp,
	})
}

type directionReq struct {
	Locale string `json:"locale"`
	RTL    bool   `json:"rtl"`
}

func (h *Handler) setDirection(w http.ResponseWriter, r *http.Request) {
	sess := h.session(w, r)
	if sess == nil {
		return
	}
	var req directionReq
	if !decode(w, r, &req) {
		return
	}
	direction, err := sess.SetDirection(req.Locale, req.RTL, sourceOf(r))
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "direction-failed", err.Error(), sess)
		return
	}
	h.writeData(w, sess, sourceOf(r), "", map[string]any{"direction": direction})
}

type checkpointReq struct {
	Label string `json:"label"`
	Note  string `json:"note"`
}

func (h *Handler) createCheckpoint(w http.ResponseWriter, r *http.Request) {
	sess := h.session(w, r)
	if sess == nil {
		return
	}
	var req checkpointReq
	if !decode(w, r, &req) {
		return
	}
	summary := sess.CreateCheckpoint(orDefault(req.Label, "checkpoint"), req.Note, sourceOf(r))
	h.writeData(w, sess, sourceOf(r), "", map[string]any{"checkpoint": summary})
}

func (h *Handler) listCheckpoints(w http.ResponseWriter, r *http.Request) {
	sess := h.session(w, r)
	if sess == nil {
		return
	}
	h.writeData(w, sess, sourceOf(r), "", map[string]any{"checkpoints": sess.ListCheckpoints()})
}

type restoreReq struct {
	CheckpointID string `json:"checkpointId"`
}

func (h *Handler) restore(w http.ResponseWriter, r *http.Request) {
	sess := h.session(w, r)
	if sess == nil {
		return
	}
	var req restoreReq
	if !decode(w, r, &req) {
		return
	}
	source := sourceOf(r)
	resp, entryID, err := sess.Restore(req.CheckpointID, source)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "restore-failed", err.Error(), sess)
		return
	}
	h.writeData(w, sess, source, entryID, resp)
}

func (h *Handler) getStatus(w http.ResponseWriter, r *http.Request) {
	sess := h.session(w, r)
	if sess == nil {
		return
	}
	state, failed, history := sess.Snapshot()
	h.writeData(w, sess, sourceOf(r), "", map[string]any{
		"state":          state,
		"failedBranches": failed,
		"history":        history,
	})
}

func orDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
