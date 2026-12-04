package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"hcdesigner/internal/server"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	data := flag.String("data", "data/store.json", "persistence file")
	delay := flag.Duration("delay", 120*time.Millisecond, "default artificial API delay")
	webDir := flag.String("web", "web", "static web directory")
	flag.Parse()

	api, err := server.New(*data, *delay)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}

	mux := http.NewServeMux()
	mux.Handle("/api/", api)
	mux.Handle("/", http.FileServer(http.Dir(*webDir)))

	log.Printf("high-contrast theme designer on http://%s (delay=%s)", *addr, *delay)
	log.Fatal(http.ListenAndServe(*addr, mux))
}
