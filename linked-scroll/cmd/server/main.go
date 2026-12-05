// Command server runs the local linked-scroll data service and serves the
// split-view web controller.
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"linkedscroll/internal/api"
	"linkedscroll/internal/service"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	webDir := flag.String("web", "web", "directory containing the web assets")
	flag.Parse()

	manager := service.NewManager()
	server := api.NewServer(manager, *webDir)

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           withLogging(server.Handler()),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("linked-scroll controller listening on %s (web: %s)", *addr, *webDir)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func withLogging(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		handler.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}
