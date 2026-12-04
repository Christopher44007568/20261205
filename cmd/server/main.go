package main

import (
	"flag"
	"log"
	"net/http"
)

const ServerVersion = "layerdebug-server/1.0.0"

func main() {
	addr := flag.String("addr", "127.0.0.1:8123", "listen address")
	root := flag.String("root", "web", "static file root")
	flag.Parse()

	mux := http.NewServeMux()
	mux.HandleFunc("/__layerdebug/version", versionHandler)
	mux.HandleFunc("/__layerdebug/health", healthHandler)
	mux.Handle("/", versionHeader(http.FileServer(http.Dir(*root))))

	log.Printf("%s listening on http://%s (root=%s)", ServerVersion, *addr, *root)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}

// versionHeader marks every response with the server version. It is purely
// informational and never reads or mutates the page's element selection.
func versionHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-LayerDebug-Server-Version", ServerVersion)
		next.ServeHTTP(w, r)
	})
}

func versionHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-LayerDebug-Server-Version", ServerVersion)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write([]byte(`{"server":"` + ServerVersion + `"}`))
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-LayerDebug-Server-Version", ServerVersion)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}
