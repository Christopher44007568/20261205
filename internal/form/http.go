package form

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed all:webassets
var webFS embed.FS

// Handler builds the complete HTTP mux for the simulator.
func (a *App) Handler(runner *OrderedRunner) (http.Handler, error) {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSONResp(w, 200, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/forms", a.listForms)
	mux.HandleFunc("POST /api/forms", a.upsertForm)
	mux.HandleFunc("GET /api/forms/{id}", a.getForm)
	mux.HandleFunc("DELETE /api/forms/{id}", a.deleteForm)
	mux.HandleFunc("GET /api/forms/{id}/analysis", a.analyzeForm)
	mux.HandleFunc("GET /api/tombstones", a.tombstones)

	mux.HandleFunc("POST /api/sessions/{id}/open", a.openSession)
	mux.HandleFunc("POST /api/sessions/{id}/close", a.closeSession)
	mux.HandleFunc("GET /api/sessions/{id}/view", a.viewSession)
	mux.HandleFunc("POST /api/sessions/{id}/fields/{field}/value", a.editField)
	mux.HandleFunc("POST /api/sessions/{id}/fields/{field}/restore", a.restoreField)
	mux.HandleFunc("POST /api/sessions/{id}/focus", a.focusField)
	mux.HandleFunc("POST /api/sessions/{id}/steps/{step}", a.goToStep)
	mux.HandleFunc("POST /api/sessions/{id}/callbacks", a.callback)
	mux.HandleFunc("GET /api/sessions/{id}/audits", a.audits)

	mux.HandleFunc("POST /api/test-runs", func(w http.ResponseWriter, r *http.Request) {
		var reqs []TestRequest
		if err := json.NewDecoder(r.Body).Decode(&reqs); err != nil {
			writeJSONResp(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSONResp(w, 200, runner.Run(reqs))
	})

	assets, err := fs.Sub(webFS, "webassets")
	if err != nil {
		return nil, err
	}
	fileServer := http.FileServer(http.FS(assets))
	mux.Handle("GET /", spaHandler{assets: assets, next: fileServer})
	return mux, nil
}

type spaHandler struct {
	assets fs.FS
	next   http.Handler
}

func (h spaHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/")
	if path == "" {
		path = "index.html"
	}
	if _, err := fs.Stat(h.assets, path); err != nil {
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/"
		h.next.ServeHTTP(w, r2)
		return
	}
	h.next.ServeHTTP(w, r)
}

func (a *App) listForms(w http.ResponseWriter, _ *http.Request) {
	forms, err := a.Store.ListForms()
	if err != nil {
		writeJSONResp(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSONResp(w, 200, map[string]any{"forms": forms})
}

func (a *App) upsertForm(w http.ResponseWriter, r *http.Request) {
	var d FormDef
	if err := json.NewDecoder(r.Body).Decode(&d); err != nil {
		writeJSONResp(w, 400, map[string]string{"error": err.Error()})
		return
	}
	report := Analyze(&d)
	if err := a.Store.SaveForm(&d); err != nil {
		writeJSONResp(w, 409, map[string]string{"error": err.Error()})
		return
	}
	writeJSONResp(w, 200, map[string]any{"form": d, "analysis": report})
}

func (a *App) getForm(w http.ResponseWriter, r *http.Request) {
	d, err := a.Store.GetForm(r.PathValue("id"))
	if err != nil {
		writeJSONResp(w, 404, map[string]string{"error": err.Error()})
		return
	}
	writeJSONResp(w, 200, map[string]any{"form": d})
}

func (a *App) deleteForm(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	out, status, msg := a.DeleteForm(r.PathValue("id"), body.Reason)
	if msg != "" {
		writeJSONResp(w, status, map[string]string{"error": msg})
		return
	}
	writeJSONResp(w, status, out)
}

func (a *App) analyzeForm(w http.ResponseWriter, r *http.Request) {
	d, err := a.Store.GetForm(r.PathValue("id"))
	if err != nil {
		writeJSONResp(w, 404, map[string]string{"error": err.Error()})
		return
	}
	writeJSONResp(w, 200, map[string]any{"analysis": Analyze(d)})
}

func (a *App) tombstones(w http.ResponseWriter, _ *http.Request) {
	stones, err := a.Store.Tombstones()
	if err != nil {
		writeJSONResp(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSONResp(w, 200, map[string]any{"tombstones": stones})
}

func (a *App) openSession(w http.ResponseWriter, r *http.Request) {
	out, status, msg := a.OpenForm(r.PathValue("id"))
	if msg != "" {
		writeJSONResp(w, status, map[string]any{"error": msg, "blocked": true})
		return
	}
	writeJSONResp(w, status, out)
}

func (a *App) closeSession(w http.ResponseWriter, r *http.Request) {
	out, status, msg := a.CloseForm(r.PathValue("id"))
	if msg != "" {
		writeJSONResp(w, status, map[string]string{"error": msg})
		return
	}
	writeJSONResp(w, status, out)
}

func (a *App) viewSession(w http.ResponseWriter, r *http.Request) {
	out, status, msg := a.view(r.PathValue("id"))
	if msg != "" {
		writeJSONResp(w, status, map[string]string{"error": msg})
		return
	}
	writeJSONResp(w, status, out)
}

type valueBody struct {
	Value any `json:"value"`
}

func (a *App) editField(w http.ResponseWriter, r *http.Request) {
	var body valueBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONResp(w, 400, map[string]string{"error": err.Error()})
		return
	}
	out, status, msg := a.Edit(r.PathValue("id"), r.PathValue("field"), body.Value)
	respondOrErr(w, out, status, msg)
}

func (a *App) restoreField(w http.ResponseWriter, r *http.Request) {
	out, status, msg := a.Restore(r.PathValue("id"), r.PathValue("field"))
	respondOrErr(w, out, status, msg)
}

func (a *App) focusField(w http.ResponseWriter, r *http.Request) {
	var body struct {
		FieldID string `json:"fieldId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONResp(w, 400, map[string]string{"error": err.Error()})
		return
	}
	out, status, msg := a.Focus(r.PathValue("id"), body.FieldID)
	respondOrErr(w, out, status, msg)
}

func (a *App) goToStep(w http.ResponseWriter, r *http.Request) {
	out, status, msg := a.GoTo(r.PathValue("id"), r.PathValue("step"))
	respondOrErr(w, out, status, msg)
}

func (a *App) callback(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CallbackID string `json:"callbackId"`
		Epoch      int    `json:"epoch"`
		Payload    string `json:"payload"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONResp(w, 400, map[string]string{"error": err.Error()})
		return
	}
	out, status, msg := a.Callback(r.PathValue("id"), body.CallbackID, body.Epoch, body.Payload)
	respondOrErr(w, out, status, msg)
}

func (a *App) audits(w http.ResponseWriter, r *http.Request) {
	writeJSONResp(w, 200, map[string]any{"audits": a.Sessions.Audits(r.PathValue("id"))})
}

func respondOrErr(w http.ResponseWriter, out map[string]any, status int, msg string) {
	if msg != "" {
		writeJSONResp(w, status, map[string]string{"error": msg})
		return
	}
	writeJSONResp(w, status, out)
}

func writeJSONResp(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
