package main

import (
	"flag"
	"log"
	"net/http"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	ledger := flag.String("ledger", "data/request-sources.jsonl", "local JSONL ledger of request origins")
	webDir := flag.String("web", "web", "directory holding the browser app (set to '' to disable static serving)")
	flag.Parse()

	store, err := OpenStore(*ledger)
	if err != nil {
		log.Fatalf("open ledger: %v", err)
	}

	mux := http.NewServeMux()
	NewServer(store).Routes(mux)

	if *webDir != "" {
		mux.Handle("GET /", http.FileServer(http.Dir(*webDir)))
		log.Printf("serving browser app from %s", *webDir)
	}

	log.Printf("history snapshot simulator listening on %s (ledger: %s)", *addr, *ledger)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}
