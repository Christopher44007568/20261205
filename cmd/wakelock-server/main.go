package main

import (
	"io/fs"
	"log"
	"net/http"
	"os"

	"readingwakelock/internal/server"
	webstatic "readingwakelock/web"
)

func main() {
	addr := ":8080"
	if value := os.Getenv("ADDR"); value != "" {
		addr = value
	}

	mux := http.NewServeMux()
	server.New().RegisterRoutes(mux)

	static, err := fs.Sub(webstatic.FS, ".")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("/", http.FileServer(http.FS(static)))

	log.Printf("reading wake-lock server listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
