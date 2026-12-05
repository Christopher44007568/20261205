// Command server runs the language-negotiation simulator: it serves the
// browser UI and the versioned negotiation / git-console / refresh APIs.
package main

import (
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"language-negotiation-sim/internal/api"
	"language-negotiation-sim/internal/gitinfo"
	"language-negotiation-sim/internal/negotiate"
	webassets "language-negotiation-sim/web"
)

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}

	engine := negotiate.NewEngine()
	gitSvc, err := gitinfo.New()
	if err != nil {
		log.Printf("git version console unavailable: %v", err)
		gitSvc = gitinfo.NewWithRoot(mustWorkingDir())
	}

	server := api.NewServer(engine, gitSvc)
	server.WebDir = resolveWebDir()
	if embedded, err := fs.Sub(webassets.Assets, "."); err == nil {
		server.EmbeddedFS = embedded
	}

	httpServer := &http.Server{
		Addr:    addr,
		Handler: server.Handler(),
	}
	log.Printf("浏览器语言协商模拟器已启动：%s（ADDR=%s）", displayURL(addr), addr)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}

func displayURL(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "http://localhost" + addr
	}
	return "http://" + addr
}

func mustWorkingDir() string {
	cwd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return cwd
}

// resolveWebDir finds a directory containing web/index.html starting from
// WEB_DIR, the current directory and its parents (covers `go run ./cmd/server`
// from the module root and from cmd/server).
func resolveWebDir() string {
	if dir := os.Getenv("WEB_DIR"); dir != "" {
		if hasIndex(dir) {
			return dir
		}
	}
	dir := mustWorkingDir()
	for {
		candidate := filepath.Join(dir, "web")
		if hasIndex(candidate) {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func hasIndex(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "index.html"))
	return err == nil && !info.IsDir()
}
