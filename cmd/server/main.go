// Command server runs the container-query card orchestrator: it serves the
// embedded front-end and the Go mock API from a single origin.
package main

import (
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"

	"container-card-orchestrator/internal/cards"
	"container-card-orchestrator/web"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:18041", "listen address")
	webDir := flag.String("web-dir", "", "optional directory with front-end assets (defaults to embedded web/)")
	flag.Parse()

	store := cards.NewStore()
	api := cards.NewHandler(store)

	mux := http.NewServeMux()
	mux.Handle("/api/", api)
	// Root subtree catch-all: /api/ is more specific and wins for API routes.
	mux.Handle("/", frontendHandler(*webDir))

	server := &http.Server{
		Addr:              *addr,
		Handler:           logging(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("容器查询卡片编排器已启动: http://%s", *addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}

// frontendHandler serves the orchestrator page and its static modules. When
// webDir is set it serves from disk (development); otherwise it uses the
// files embedded into the Go binary.
func frontendHandler(webDir string) http.Handler {
	if webDir != "" {
		if info, err := os.Stat(webDir); err == nil && info.IsDir() {
			log.Printf("使用磁盘前端目录: %s", webDir)
			return http.FileServer(http.Dir(webDir))
		}
		log.Printf("web-dir %q 不可用，回退到嵌入资源", webDir)
	}
	sub, err := fs.Sub(web.Assets(), ".")
	if err != nil {
		log.Fatalf("embed root: %v", err)
	}
	return http.FileServer(http.FS(sub))
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Printf("%s %s -> %d (%s)", r.Method, r.URL.RequestURI(), rec.status, time.Since(start).Round(time.Millisecond))
	})
}
