// Command server runs the localized accessibility-announcement simulator.
package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"strconv"
	"strings"

	"a11y-announcer/backend/internal/golden"
	"a11y-announcer/backend/internal/i18n"
	"a11y-announcer/backend/internal/simulator"
)

type batchRequest struct {
	BatchID   string   `json:"batchId"`
	RecordIDs []string `json:"recordIds"`
	Attempt   int      `json:"attempt"`
	Locale    string   `json:"locale"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, detail string) {
	writeJSON(w, status, map[string]string{"error": detail})
}

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	webDir := flag.String("web", "../web", "directory containing the web client")
	flag.Parse()

	mux := http.NewServeMux()
	registerRoutes(mux)
	mux.Handle("GET /", http.FileServer(http.Dir(*webDir)))

	log.Printf("accessibility announcer simulator listening on %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

func registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/locales", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"locales": i18n.Locales})
	})
	mux.HandleFunc("GET /api/samples", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(golden.MustJSON())
	})
	mux.HandleFunc("GET /api/messages", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		locale := q.Get("locale")
		messageID := q.Get("messageId")
		if !i18n.IsLocale(locale) {
			writeError(w, http.StatusBadRequest, "unsupported locale: "+locale)
			return
		}
		args := map[string]string{}
		for key, values := range q {
			if key == "locale" || key == "messageId" {
				continue
			}
			args[key] = values[len(values)-1]
		}
		text, err := i18n.Format(locale, messageID, args)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"locale":    locale,
			"messageId": messageID,
			"text":      text,
		})
	})
	mux.HandleFunc("POST /api/simulate/batch", func(w http.ResponseWriter, r *http.Request) {
		var req batchRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
			return
		}
		if strings.TrimSpace(req.BatchID) == "" || len(req.RecordIDs) == 0 {
			writeError(w, http.StatusBadRequest, "batchId and recordIds are required")
			return
		}
		locale := req.Locale
		if locale == "" {
			locale = "en"
		}
		if !i18n.IsLocale(locale) {
			writeError(w, http.StatusBadRequest, "unsupported locale: "+locale)
			return
		}
		result := simulator.SimulateBatch(req.BatchID, req.RecordIDs, req.Attempt)
		summary, _ := i18n.Format(locale, i18n.MsgBatchSummary, map[string]string{
			"batchId":   result.BatchID,
			"succeeded": strconv.Itoa(result.Succeeded),
			"failed":    strconv.Itoa(result.Failed),
		})
		announcements := map[string]string{i18n.MsgBatchSummary: summary}
		if result.Failed > 0 {
			failure, _ := i18n.Format(locale, i18n.MsgBatchFailed, map[string]string{
				"batchId": result.BatchID,
				"detail":  simulator.FailureDetail(result),
			})
			announcements[i18n.MsgBatchFailed] = failure
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"result":        result,
			"announcements": announcements,
		})
	})
}
