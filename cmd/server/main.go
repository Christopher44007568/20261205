package main

import (
	"log"
	"net/http"
	"os"

	"localnumber/internal/api"
)

func main() {
	mux := http.NewServeMux()
	service := api.NewService()
	service.Routes(mux)

	addr := os.Getenv("LOCALNUMBER_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	log.Printf("local number parser listening on http://%s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
