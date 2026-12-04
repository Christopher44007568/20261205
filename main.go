package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"

	"github.com/example/share-flow/internal/share"
)

//go:embed web
var webFS embed.FS

func main() {
	store := share.NewStore()
	constructor := share.NewConstructor(store)
	api := share.NewHandler(store, constructor)

	mux := http.NewServeMux()
	mux.Handle("/api/", api)
	mux.Handle("GET /healthz", api)

	static, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("/", http.FileServerFS(static))

	addr := ":8080"
	if v := os.Getenv("ADDR"); v != "" {
		addr = v
	}
	log.Printf("share-flow listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
