package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	address := os.Getenv("ADDR")
	if address == "" {
		if port := os.Getenv("PORT"); port != "" {
			address = ":" + port
		} else {
			address = ":3000"
		}
	}
	log.Printf("cross-language anchor mapper listening on %s", address)
	if err := http.ListenAndServe(address, NewApp().Handler()); err != nil {
		log.Fatal(err)
	}
}
