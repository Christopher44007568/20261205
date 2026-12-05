package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"uid5-0030/internal/httpx"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	flag.Parse()

	server := &http.Server{
		Addr:              *addr,
		Handler:           httpx.NewServer(httpx.EmbeddedWeb()).Routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("multilang address editor listening on http://localhost%s", *addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
