// Command errcenter is a local-only demo service for the accessible error
// recovery center. All boundary data is generated per request and never
// stored server-side, so state only lives for the current request.
package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"time"
)

// Issue is a single validation finding returned to the client.
type Issue struct {
	ID         string `json:"id"`
	Severity   string `json:"severity"` // blocking | suggestion | warning
	Section    string `json:"section"`
	Field      string `json:"field"`
	Label      string `json:"label"`
	Message    string `json:"message"`
	Suggestion string `json:"suggestion,omitempty"`
	FixValue   string `json:"fixValue,omitempty"`
}

// FieldSpec describes one form field known to the validator.
type FieldSpec struct {
	Section string
	Name    string
	Label   string
	Kind    string // text | email | number | date | select
	Min     float64
	Max     float64
	MaxLen  int
	Options []string
}

var formSchema = []FieldSpec{
	{Section: "basic", Name: "title", Label: "标题", Kind: "text", MaxLen: 20},
	{Section: "basic", Name: "amount", Label: "金额", Kind: "number", Min: 0, Max: 10000},
	{Section: "contact", Name: "email", Label: "邮箱", Kind: "email", MaxLen: 50},
	{Section: "contact", Name: "phone", Label: "电话", Kind: "text", MaxLen: 11},
	{Section: "schedule", Name: "due", Label: "截止日期", Kind: "date"},
	{Section: "schedule", Name: "priority", Label: "优先级", Kind: "select", Options: []string{"low", "mid", "high"}},
}

// objects are the demo records the user can switch between. They are
// static reference data; nothing the user does mutates them.
var objects = []map[string]string{
	{"id": "alpha", "name": "对象 Alpha"},
	{"id": "beta", "name": "对象 Beta"},
	{"id": "gamma", "name": "对象 Gamma"},
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8787", "listen address")
	flag.Parse()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/objects", handleObjects)
	mux.HandleFunc("POST /api/validate", handleValidate)
	mux.HandleFunc("POST /api/submit", handleSubmit)
	mux.Handle("/", http.FileServer(http.Dir("static")))

	srv := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("errcenter listening on http://%s", *addr)
	log.Fatal(srv.ListenAndServe())
}
