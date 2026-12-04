package api

import (
	"encoding/json"
	"net/http"

	"multilang-compare/internal/compare"
	"multilang-compare/internal/session"
)

// Envelope is the single response shape for every endpoint. Its field
// structure is fixed so clients can retry requests locally and parse older
// responses without ambiguity.
type Envelope struct {
	OK             bool                   `json:"ok"`
	SchemaVersion  int                    `json:"schemaVersion"`
	SessionID      string                 `json:"sessionId,omitempty"`
	Version        int                    `json:"version,omitempty"`
	Source         string                 `json:"source,omitempty"`
	EntryID        string                 `json:"entryId,omitempty"`
	Data           json.RawMessage        `json:"data,omitempty"`
	Error          *APIError              `json:"error,omitempty"`
	FailedBranches []session.FailedBranch `json:"failedBranches,omitempty"`
}

// APIError carries a stable code plus a human-readable message.
type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type Handler struct {
	Store *session.Store
}

func New(store *session.Store) *Handler {
	return &Handler{Store: store}
}

func (h *Handler) write(w http.ResponseWriter, status int, env Envelope) {
	env.SchemaVersion = compare.SchemaVersion
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(env)
}

func (h *Handler) writeError(w http.ResponseWriter, status int, code, message string, sess *session.Session) {
	env := Envelope{OK: false, Error: &APIError{Code: code, Message: message}}
	if sess != nil {
		_, failed, _ := sess.Snapshot()
		env.FailedBranches = failed
	}
	h.write(w, status, env)
}

func (h *Handler) writeData(w http.ResponseWriter, sess *session.Session, source, entryID string, payload any) {
	raw, err := json.Marshal(payload)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "encode-failed", err.Error(), sess)
		return
	}
	state, failed, _ := sess.Snapshot()
	h.write(w, http.StatusOK, Envelope{
		OK: true, SessionID: state.ID, Version: state.Version,
		Source: source, EntryID: entryID, Data: raw, FailedBranches: failed,
	})
}

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		http.Error(w, `{"ok":false,"error":{"code":"bad-json","message":`+
			strconvQuote(err.Error())+`}}`, http.StatusBadRequest)
		return false
	}
	return true
}

func strconvQuote(s string) string {
	raw, _ := json.Marshal(s)
	return string(raw)
}
