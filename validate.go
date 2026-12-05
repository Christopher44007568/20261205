package main

import (
	"encoding/json"
	"hash/fnv"
	"net/http"
	"strconv"
	"time"
)

// validateRequest is the per-request payload. The server keeps no session:
// everything needed to reproduce the boundary data is inside the request.
type validateRequest struct {
	Object  string            `json:"object"`
	Values  map[string]string `json:"values"`
	Ignores map[string]string `json:"ignores"`
	Slow    bool              `json:"slow"`
}

// validateResponse carries the issues plus an echo token so the client can
// detect late (stale) responses without the server keeping state.
type validateResponse struct {
	Object string  `json:"object"`
	Issues []Issue `json:"issues"`
	Echo   string  `json:"echo"`
	Late   bool    `json:"late"`
}

func handleObjects(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"objects": objects})
}

func handleValidate(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeValidate(w, r)
	if !ok {
		return
	}
	if req.Slow {
		// Boundary case: a slow validator whose result may arrive after the
		// user has moved on. The client must treat it as read-only.
		time.Sleep(1200 * time.Millisecond)
	}
	issues := runValidation(req.Object, req.Values, req.Ignores)
	writeJSON(w, http.StatusOK, validateResponse{
		Object: req.Object,
		Issues: issues,
		Echo:   echoToken(req),
		Late:   req.Slow,
	})
}

func handleSubmit(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeValidate(w, r)
	if !ok {
		return
	}
	issues := runValidation(req.Object, req.Values, req.Ignores)
	blocking := 0
	for _, is := range issues {
		if is.Severity == "blocking" {
			blocking++
		}
	}
	if blocking > 0 {
		// 422: the client must keep the current selection and not reload.
		writeJSON(w, http.StatusUnprocessableEntity, validateResponse{
			Object: req.Object,
			Issues: issues,
			Echo:   echoToken(req),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"object": req.Object,
		"ok":     true,
		"echo":   echoToken(req),
	})
}

func decodeValidate(w http.ResponseWriter, r *http.Request) (validateRequest, bool) {
	var req validateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return req, false
	}
	if !knownObject(req.Object) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown object"})
		return req, false
	}
	if req.Values == nil {
		req.Values = map[string]string{}
	}
	if req.Ignores == nil {
		req.Ignores = map[string]string{}
	}
	return req, true
}

func knownObject(id string) bool {
	for _, o := range objects {
		if o["id"] == id {
			return true
		}
	}
	return false
}

// echoToken fingerprints the request so the client can match a response to
// the exact request that produced it, without any server-side storage.
func echoToken(req validateRequest) string {
	h := fnv.New64a()
	_ = json.NewEncoder(h).Encode(req)
	return strconv.FormatUint(h.Sum64(), 16)
}
