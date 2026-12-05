package main

import (
	"flag"
	"log"
	"net/http"

	"multilang-filename/internal/service"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	webDir := flag.String("web", "web", "static page directory")
	flag.Parse()

	store := service.NewStore(service.DefaultScenarios())
	server := service.NewServer(store)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/{rest...}", server.Handler().ServeHTTP)
	mux.HandleFunc("POST /api/{rest...}", server.Handler().ServeHTTP)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		http.FileServer(http.Dir(*webDir)).ServeHTTP(w, r)
	})

	log.Printf("multilingual filename service listening on %s", *addr)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}
