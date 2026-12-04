package main

import (
	"flag"
	"log"
	"net/http"

	"l10ncheck/internal/server"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	webDir := flag.String("web", "web", "directory of static frontend assets")
	auditCap := flag.Int("audit-cap", 500, "maximum number of audit entries kept in memory")
	flag.Parse()

	handler, auditLog, _ := server.New(server.Config{WebDir: *webDir, AuditCap: *auditCap})
	log.Printf("l10ncheck listening on %s (web=%s, audit capacity=%d)", *addr, *webDir, *auditCap)
	log.Printf("audit log records request sources only and never touches drafts; entries=%d", len(auditLog.Entries()))
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}
