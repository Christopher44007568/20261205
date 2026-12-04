package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"

	"mqbuilder/internal/api"
	"mqbuilder/internal/store"
)

//go:embed web/*
var webFS embed.FS

func main() {
	st := store.New()
	server := api.New(st)

	static, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	server.Mux.Handle("GET /", http.FileServerFS(static))

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	log.Printf("CSS 媒体特性查询构建器 listening on http://localhost%s", addr)
	if err := http.ListenAndServe(addr, server.Mux); err != nil {
		log.Fatal(err)
	}
}
