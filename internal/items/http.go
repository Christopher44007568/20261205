package items

import (
	"encoding/json"
	"net/http"
)

// HTTPHandler exposes the ticket board and background insertion endpoints.
func HTTPHandler(store *Store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/items", func(w http.ResponseWriter, r *http.Request) {
		items := store.List()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "items": items, "total": len(items),
		})
	})
	mux.HandleFunc("POST /api/items/insert", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Count    int    `json:"count"`
			Position string `json:"position"`
		}
		if r.ContentLength != 0 {
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
			if err := dec.Decode(&req); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "code": "invalid_json", "error": err.Error()})
				return
			}
		}
		result := store.Insert(req.Count, req.Position)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "inserted": result.Inserted, "total": result.Total,
		})
	})
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
