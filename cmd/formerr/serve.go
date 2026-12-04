package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"

	"formerr/internal/httpserver"
)

func runServe(args []string) error {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := flags.String("addr", "127.0.0.1:18099", "listen address")
	if err := flags.Parse(args); err != nil {
		return err
	}
	server := httpserver.NewDemoServer()
	fmt.Fprintf(os.Stderr, "formerr demo server listening on http://%s/  (try /?lang=ja-JP)\n", *addr)
	return http.ListenAndServe(*addr, server.Handler())
}
