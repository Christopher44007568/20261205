package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
)

// job is one unit of work for the FIFO dispatcher. The worker writes
// the HTTP response itself so responses are emitted strictly in
// request-arrival order, and closes done so the handler can return.
type job struct {
	kind string // "records" or "convert"
	req  ConvertRequest
	w    http.ResponseWriter
	done chan struct{}
}

// dispatcher serializes all API work through a single goroutine.
// Responses are therefore written in the exact order requests
// arrived, and a failed job never blocks later retries.
type dispatcher struct {
	queue  chan job
	seq    atomic.Int64
	dataDir string
}

func newDispatcher(dataDir string) *dispatcher {
	d := &dispatcher{queue: make(chan job, 256), dataDir: dataDir}
	go d.run()
	return d
}

func (d *dispatcher) run() {
	for j := range d.queue {
		seq := d.seq.Add(1)
		switch j.kind {
		case "records":
			writeJSON(j.w, http.StatusOK, map[string]any{
				"seq":     seq,
				"columns": columns(),
				"records": dataset(),
			})
		case "convert":
			d.handleConvert(j, seq)
		}
		close(j.done)
	}
}

func (d *dispatcher) handleConvert(j job, seq int64) {
	cards, err := convert(j.req)
	if err != nil {
		// Explainable failure: original layout stays, client may retry.
		writeJSON(j.w, http.StatusInternalServerError, map[string]any{
			"seq":     seq,
			"error":   err.Error(),
			"layout":  "table",
			"retriable": true,
		})
		return
	}
	resp := ConvertResponse{Layout: "cards", Cards: cards, Seq: seq}
	name, err := persist(d.dataDir, seq, resp)
	if err != nil {
		writeJSON(j.w, http.StatusInternalServerError, map[string]any{
			"seq":       seq,
			"error":     "persist failed: " + err.Error(),
			"layout":    "table",
			"retriable": true,
		})
		return
	}
	// Only after the file really exists on disk do we report done.
	resp.Persisted = true
	resp.File = name
	writeJSON(j.w, http.StatusOK, resp)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func main() {
	root := "."
	if _, err := os.Stat(filepath.Join(root, "web")); err != nil {
		root = ".."
	}
	webDir := filepath.Join(root, "web")
	dataDir := filepath.Join(root, "data")
	d := newDispatcher(dataDir)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/records", func(w http.ResponseWriter, r *http.Request) {
		done := make(chan struct{})
		d.queue <- job{kind: "records", w: w, done: done}
		<-done
	})
	mux.HandleFunc("POST /api/adapter/convert", func(w http.ResponseWriter, r *http.Request) {
		var req ConvertRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad request: " + err.Error()})
			return
		}
		done := make(chan struct{})
		d.queue <- job{kind: "convert", req: req, w: w, done: done}
		<-done
	})
	mux.Handle("/", http.FileServer(http.Dir(webDir)))

	addr := os.Getenv("DV_ADDR")
	if addr == "" {
		addr = "127.0.0.1:18080"
	}
	log.Printf("data viewer listening on http://%s (web=%s data=%s)", addr, webDir, dataDir)
	log.Fatal(http.ListenAndServe(addr, mux))
}
