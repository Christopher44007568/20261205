package main

import (
	"log"
	"net/http"
	"os"

	"multilang-compare/internal/api"
	"multilang-compare/internal/session"
)

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	handler := api.New(session.NewStore())
	mux := http.NewServeMux()
	mux.Handle("/api/", handler.Routes())
	mux.Handle("/", http.FileServer(http.Dir("web")))

	log.Printf("multilang-compare listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
