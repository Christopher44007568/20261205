// Command density-console runs the local backend for the switchable-density
// admin work interface. It serves the embedded web console and the density
// regulator / work-item JSON API on 127.0.0.1:18047 by default.
package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"density-console/internal/density"
	"density-console/internal/items"
	"density-console/web"
)

func main() {
	addr := flag.String("addr", "", "listen address (default 127.0.0.1:18047; env DENSITY_ADDR/PORT)")
	dataDir := flag.String("data-dir", envOr("DENSITY_DATA_DIR", ""), "directory for regulator JSON persistence (empty = in-memory)")
	flag.Parse()

	listenAddr := *addr
	if listenAddr == "" {
		switch {
		case os.Getenv("DENSITY_ADDR") != "":
			listenAddr = os.Getenv("DENSITY_ADDR")
		case os.Getenv("PORT") != "":
			port := os.Getenv("PORT")
			if strings.Contains(port, ":") {
				listenAddr = port
			} else {
				listenAddr = "127.0.0.1:" + port
			}
		default:
			listenAddr = "127.0.0.1:18047"
		}
	}

	reg, err := density.NewRegulator(*dataDir, time.Now)
	if err != nil {
		log.Fatalf("init density regulator: %v", err)
	}
	itemStore := items.NewStore(time.Now)

	mux := http.NewServeMux()
	densityHandler := density.NewServer(reg).Handler()
	itemsHandler := items.HTTPHandler(itemStore)
	// Register both the subtree prefix and the exact collection path so
	// GET /api/items (no trailing slash) reaches the sub-router.
	mux.Handle("/api/density/", densityHandler)
	mux.Handle("/api/density", densityHandler)
	mux.Handle("/api/items/", itemsHandler)
	mux.Handle("/api/items", itemsHandler)
	mux.Handle("/", http.FileServer(http.FS(web.Assets)))

	server := &http.Server{
		Addr:              listenAddr,
		Handler:           logging(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("density-console listening on http://%s/ (data-dir=%q)", listenAddr, *dataDir)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rw := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rw, r)
		if r.URL.Path != "/api/density/state" {
			log.Printf("%s %s -> %d (%s)", r.Method, r.URL.RequestURI(), rw.status, time.Since(start).Round(time.Millisecond))
		}
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}
