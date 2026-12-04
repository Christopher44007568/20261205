package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"

	"icuwb/internal/api"
	"icuwb/internal/store"
)

//go:embed all:assets
var webFS embed.FS

func main() {
	doc, params := store.Seed()
	st := store.New(doc)
	handler := &api.Handler{Store: st, Params: params}

	mux := http.NewServeMux()
	handler.Routes(mux)

	static, err := fs.Sub(webFS, "assets")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("GET /", http.FileServerFS(static))

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	log.Printf("ICU workbench listening on http://localhost%s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
