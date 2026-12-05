// Command legacy-locale-migration hosts the local legacy locale-code migration
// wizard and its deterministic sample API. The web UI is embedded so the demo
// runs as a single self-contained Go binary.
package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"os"

	"legacy-locale-migration/internal/server"
)

//go:embed all:web
var webAssets embed.FS

func main() {
	addr := flag.String("addr", envOr("MIGRATION_ADDR", "127.0.0.1:18023"), "HTTP listen address")
	flag.Parse()

	web, err := fs.Sub(webAssets, "web")
	if err != nil {
		log.Fatalf("locate embedded web assets: %v", err)
	}

	srv := server.New(*addr, web)
	if err := srv.ListenAndServe(); err != nil && err.Error() != "http: Server closed" {
		log.Fatalf("server error: %v", err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
