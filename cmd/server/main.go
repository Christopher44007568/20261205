// Command server runs the pseudo-localization preview data service and hosts
// the embedded vanilla-JS preview application.
package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"

	"pseudoloc/internal/api"
	"pseudoloc/internal/store"
)

//go:embed all:assets
var assetsFS embed.FS

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	addr := flag.String("addr", envOr("ADDR", ":8080"), "HTTP listen address")
	flag.Parse()

	st := store.New(store.SeedCatalog())
	handler := &api.Handler{Store: st}

	mux := http.NewServeMux()
	handler.Routes(mux)

	staticSub, err := fs.Sub(assetsFS, "assets")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("GET /", http.FileServerFS(staticSub))

	server := &http.Server{
		Addr:    *addr,
		Handler: handler.VersionMiddleware(mux),
	}

	displayAddr := *addr
	if strings.HasPrefix(displayAddr, ":") {
		displayAddr = "127.0.0.1" + displayAddr
	}
	log.Printf("%s/%s data service listening on http://%s", api.ServiceName, api.ServerVersion, displayAddr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
