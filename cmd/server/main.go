// Command server runs the font-flicker detector API and web UI.
package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"fontflicker/internal/handler"
	"fontflicker/internal/store"
)

func main() {
	addr := flag.String("addr", envOr("FF_ADDR", ":8080"), "listen address")
	baseDir := flag.String("base", envOr("FF_BASE", "."), "project base directory")
	dataFile := flag.String("data", envOr("FF_DATA", ""), "JSON store path (defaults to <base>/data/store.json)")
	flag.Parse()

	if *dataFile == "" {
		*dataFile = filepath.Join(*baseDir, "data", "store.json")
	}
	fontDir := filepath.Join(*baseDir, "web", "assets", "fonts")
	webDir := filepath.Join(*baseDir, "web")

	st, err := store.Open(*dataFile)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}

	mux := http.NewServeMux()
	handler.New(st, fontDir).Register(mux)

	// Static UI assets.
	fs := http.FileServer(http.Dir(webDir))
	mux.Handle("GET /", fs)

	server := &http.Server{
		Addr:              *addr,
		Handler:           withLogging(mux),
		ReadHeaderTimeout: 5_000_000_000,
	}
	log.Printf("font-flicker detector listening on %s (data=%s)", *addr, *dataFile)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("%s %s", r.Method, r.URL.RequestURI())
		next.ServeHTTP(w, r)
	})
}
