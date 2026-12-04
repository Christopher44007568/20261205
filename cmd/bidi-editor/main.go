package main

import (
	"flag"
	"log"

	"bidi-editor/server"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	staticDir := flag.String("static", "web", "directory containing static web assets")
	flag.Parse()

	log.Printf("bidi editor listening on %s (static: %s)", *addr, *staticDir)
	if err := server.ListenAndServe(*addr, *staticDir); err != nil {
		log.Fatal(err)
	}
}
