// Command lang-preference-inheritor hosts the local user-language preference
// inheritor: a Go HTTP API with deterministic scenario test endpoints plus an
// embedded native web workbench. All account profiles and multilingual
// resources live in the local data directory; no network dependency.
package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"os"

	"lang-preference-inheritor/internal/server"
)

//go:embed all:web
var webAssets embed.FS

func main() {
	addr := flag.String("addr", envOr("LANG_INHERIT_ADDR", "127.0.0.1:18016"), "HTTP listen address")
	dataDir := flag.String("data-dir", envOr("LANG_INHERIT_DATA", "data"), "local data directory (accounts, sources, i18n resources)")
	flag.Parse()

	web, err := fs.Sub(webAssets, "web")
	if err != nil {
		log.Fatalf("locate embedded web assets: %v", err)
	}

	srv, err := server.New(*addr, *dataDir, web)
	if err != nil {
		log.Fatalf("open local store: %v", err)
	}
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
