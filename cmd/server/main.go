package main

import (
	"flag"
	"log"
	"net/http"

	"bidiform/internal/server"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	webDir := flag.String("web", "web", "static web directory")
	flag.Parse()

	srv := server.New(*webDir)
	log.Printf("bidiform listening on http://localhost%s (web=%s)", *addr, *webDir)
	if err := http.ListenAndServe(*addr, srv.Handler()); err != nil {
		log.Fatal(err)
	}
}
