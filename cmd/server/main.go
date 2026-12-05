package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"overflowlab/internal/api"
	"overflowlab/internal/lab"
)

func main() {
	addr := flag.String("addr", defaultAddr(), "HTTP listen address")
	flag.Parse()

	logger := log.New(os.Stdout, "overflowlab ", log.LstdFlags)
	handler := api.New(lab.NewCatalog(), logger)
	server := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	logger.Printf("listening on http://%s", *addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Fatal(err)
	}
}

func defaultAddr() string {
	if value := os.Getenv("ADDR"); value != "" {
		return value
	}
	return "127.0.0.1:8080"
}
