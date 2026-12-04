// Command server hosts the ARIA inspector frontend and the local mock API
// used for development. The mock API lives under /api/aria/; everything else
// is served from the web/ directory.
package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"aria-inspector/internal/mockapi"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8787", "listen address")
	webDir := flag.String("web", defaultWebDir(), "directory with static frontend files")
	flag.Parse()

	mux := http.NewServeMux()
	mockapi.NewServer().RegisterRoutes(mux)
	mux.Handle("/", http.FileServer(http.Dir(*webDir)))

	log.Printf("ARIA inspector dev server on http://%s (web root: %s)", *addr, *webDir)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

func defaultWebDir() string {
	// Prefer ./web relative to the working directory; fall back to the
	// web/ directory next to the source tree root when run via `go run`.
	if info, err := os.Stat("web"); err == nil && info.IsDir() {
		return "web"
	}
	exe, err := os.Executable()
	if err == nil {
		candidate := filepath.Join(filepath.Dir(exe), "..", "..", "web")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	return "web"
}
