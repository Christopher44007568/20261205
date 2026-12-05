// Command langpack-mockserver serves the dynamic language-pack workbench:
// embedded browser assets under web/, deterministic versioned pack fixtures
// under testdata/packs and local fallback packs under testdata/fallback.
//
// Usage:
//
//	go run . [-addr 127.0.0.1:8080]
//	ADDR=:9090 go run .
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

	"langpackloader/internal/mockserver"
)

//go:embed all:web
var webAssets embed.FS

//go:embed all:testdata
var dataAssets embed.FS

func main() {
	addr := flag.String("addr", envOr("ADDR", "127.0.0.1:8080"), "listen address (host:port)")
	flag.Parse()

	packFS, err := fs.Sub(dataAssets, "testdata/packs")
	if err != nil {
		log.Fatalf("pack fs: %v", err)
	}
	fallbackFS, err := fs.Sub(dataAssets, "testdata/fallback")
	if err != nil {
		log.Fatalf("fallback fs: %v", err)
	}
	webFS, err := fs.Sub(webAssets, "web")
	if err != nil {
		log.Fatalf("web fs: %v", err)
	}

	srv := mockserver.New(mockserver.Config{
		PackFS:     packFS,
		WebFS:      webFS,
		FallbackFS: fallbackFS,
	})

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("dynamic language pack mock server listening on http://%s", *addr)
		log.Printf("  workbench:      http://%s/", *addr)
		log.Printf("  manifest v2:    http://%s/api/manifest", *addr)
		log.Printf("  mock control:    POST http://%s/mock/control", *addr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server: %v", err)
		}
	}()

	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
