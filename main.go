package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"

	"pluralboundary/internal/plural"
	"pluralboundary/internal/server"
)

//go:embed web
var webAssets embed.FS

func main() {
	languages := plural.BuiltinLanguages()
	registry := map[string]*plural.Language{}
	for _, lang := range languages {
		if lang.ParseErr != nil {
			log.Fatalf("invalid builtin rule for %s: %v", lang.Tag, lang.ParseErr)
		}
		registry[lang.Tag] = lang
	}

	store := server.NewStore(languages)
	handlers := &server.Handlers{Store: store, Languages: registry}

	mux := http.NewServeMux()
	mux.Handle("/api/v1/", handlers.Routes())

	webRoot, err := fs.Sub(webAssets, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("/", http.FileServerFS(webRoot))

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	log.Printf("plural boundary matrix listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
