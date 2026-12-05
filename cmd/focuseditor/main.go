// Command focuseditor runs the local focus-visibility strategy editor.
package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"focuseditor/internal/policy"
	"focuseditor/internal/server"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8088", "local listen address")
	webDir := flag.String("web", "web", "directory containing static frontend assets")
	dataDir := flag.String("data", "data", "directory for the editable local policy")
	flag.Parse()

	store, err := policy.NewStore(filepath.Join(*dataDir, "policy.json"), policy.DefaultThemes())
	if err != nil {
		log.Fatalf("policy store: %v", err)
	}

	staticFS := http.FileServer(http.Dir(*webDir))
	srv := server.New(store, staticFS)

	log.Printf("focus-visibility editor serving http://%s (Ctrl-C to stop)", *addr)
	if err := http.ListenAndServe(*addr, srv.Handler()); err != nil {
		log.Fatal(err)
		os.Exit(1)
	}
}
