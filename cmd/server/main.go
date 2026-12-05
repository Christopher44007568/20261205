// Command server runs the CSS Grid Area Editor: it serves the embedded
// front-end and the Grid 区域流程 Go request-proxy API from a single origin.
package main

import (
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"

	"grid-area-editor/internal/gridflow"
	"grid-area-editor/web"
)

func main() {
	defaultAddr := envOr("GRID_EDITOR_ADDR", envOr("ADDR", "127.0.0.1:18042"))
	if port := os.Getenv("PORT"); port != "" && os.Getenv("GRID_EDITOR_ADDR") == "" && os.Getenv("ADDR") == "" {
		defaultAddr = "127.0.0.1:" + port
	}
	addr := flag.String("addr", defaultAddr, "listen address")
	webDir := flag.String("web-dir", "", "optional directory with front-end assets (defaults to embedded web/)")
	flag.Parse()

	proxy := gridflow.NewProxy()
	api := gridflow.NewHandler(proxy)

	mux := http.NewServeMux()
	mux.Handle("/api/", api)
	mux.Handle("/", frontendHandler(*webDir))

	server := &http.Server{
		Addr:              *addr,
		Handler:           logging(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("CSS Grid 区域编辑器已启动: http://%s", *addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// frontendHandler serves the editor page and static modules. When webDir is
// set and exists it serves from disk (development); otherwise embedded assets.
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
