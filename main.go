package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"

	"localdaterange/internal/api"
	"localdaterange/internal/store"
)

//go:embed all:web
var webFS embed.FS

func main() {
	handler := &api.Handler{Store: store.New()}
	mux := handler.Routes()

	static, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("GET /", http.FileServerFS(static))

	addr := os.Getenv("PORT")
	if addr == "" {
		addr = ":8080"
	}
	log.Printf("localized date-range service listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
