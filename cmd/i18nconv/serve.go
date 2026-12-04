package main

import (
	"flag"
	"fmt"
	"net/http"

	"i18nconv/internal/server"
)

func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := fs.String("addr", ":8080", "listen address")
	exportDir := fs.String("export-dir", "exports", "directory for confirmed exports")
	if err := fs.Parse(args); err != nil {
		return err
	}
	mgr, _, err := newManager()
	if err != nil {
		return err
	}
	srv := server.New(mgr, *exportDir)
	fmt.Println("listening on", *addr)
	return http.ListenAndServe(*addr, srv.Handler())
}
