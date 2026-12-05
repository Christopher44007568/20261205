// Command server runs the Nested Return Path Animator mock API and hosts the
// vanilla ES-module visualizer from the embedded assets directory.
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"nrpa/internal/nrpa"
)

//go:embed all:assets
var assetsFS embed.FS

func main() {
	addr := flag.String("addr", envOr("ADDR", "127.0.0.1:19058"), "listen address (or ADDR env)")
	flag.Parse()

	api := nrpa.NewServer()
	mux := http.NewServeMux()
	mux.Handle("/api/", api.Handler())

	staticSub, err := fs.Sub(assetsFS, "assets")
	if err != nil {
		log.Fatalf("assets: %v", err)
	}
	// Registered without a method so the more specific /api/ subtree wins
	// for API calls; the file server handles GET/HEAD for the embedded UI.
	mux.Handle("/", http.FileServer(http.FS(staticSub)))

	srv := &http.Server{
		Addr:              *addr,
		Handler:           logRequests(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("嵌套返回路径动画器 (nrpa %s, %s) listening on http://%s",
			nrpa.ServiceVersion, nrpa.APIVersion, *addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server: %v", err)
		}
	}()

	<-stop
	log.Printf("shutting down")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.RequestURI(), time.Since(start).Round(time.Millisecond))
	})
}
