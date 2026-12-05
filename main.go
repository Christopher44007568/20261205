package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"flowdesigner/internal/server"
	"flowdesigner/web"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	flag.Parse()

	handler := server.New(web.Assets, server.Options{
		DefaultDelay: 0,
		MaxDelay:     3 * time.Second,
	})

	log.Printf("flow designer shell listening on %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, handler))
}
