// Command server runs the layout-shift observatory Go proxy and serves the
// browser dashboard from web/static.
package main

import (
	"flag"
	"log"
	"net/http"

	"layoutshift-observatory/internal/proxy"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	staticDir := flag.String("static", "web/static", "directory containing the dashboard files")
	flag.Parse()

	staticHandler := http.FileServer(http.Dir(*staticDir))
	server := proxy.NewServer(staticHandler)

	log.Printf("layout-shift observatory listening on %s (static: %s)", *addr, *staticDir)
	if err := http.ListenAndServe(*addr, server.Routes()); err != nil {
		log.Fatal(err)
	}
}
