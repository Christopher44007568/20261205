// Command zomaudit serves the browser zoom auditor dashboard, the local test
// pages and the versioned audit API over localhost.
package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"zomaudit/internal/server"
	"zomaudit/internal/store"
)

//go:embed all:web
var webRoot embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	baseDir := flag.String("data", ".", "working directory holding testpages/ and audit data")
	flag.Parse()

	pageDir := filepath.Join(*baseDir, "testpages")
	if err := os.MkdirAll(pageDir, 0o755); err != nil {
		log.Fatalf("create testpages dir: %v", err)
	}
	dataFile := filepath.Join(*baseDir, "data", "audit-state.json")
	st, err := store.Open(dataFile)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	webFS, err := fs.Sub(webRoot, "web")
	if err != nil {
		log.Fatalf("web assets: %v", err)
	}
	srv, err := server.New(st, pageDir, webFS)
	if err != nil {
		log.Fatalf("build server: %v", err)
	}

	log.Printf("浏览器缩放审计器 listening on http://%s", *addr)
	if err := http.ListenAndServe(*addr, srv.Handler()); err != nil {
		log.Fatal(err)
	}
}
