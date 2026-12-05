package main

import (
	"context"
	"errors"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"pointer-gesture-coordinator/internal/gesturelab"
	"pointer-gesture-coordinator/web"
)

func main() {
	addr := flag.String("addr", "", "监听地址，默认 127.0.0.1:18040；PORT 环境变量可覆盖端口")
	webDir := flag.String("web-dir", "", "从磁盘读取前端目录（开发用）；默认使用内嵌资源")
	flag.Parse()

	if *addr == "" {
		if port := os.Getenv("PORT"); port != "" {
			*addr = "127.0.0.1:" + port
		} else {
			*addr = "127.0.0.1:18040"
		}
	}

	upstream, err := gesturelab.NewUpstream()
	if err != nil {
		log.Fatalf("启动本地模拟上游失败: %v", err)
	}
	defer func() { _ = upstream.Close() }()

	proxy := gesturelab.NewRetryProxy(upstream.BaseURL())
	api := gesturelab.NewServer(proxy)

	mux := http.NewServeMux()
	mux.Handle("/api/", api.Routes())
	mux.Handle("/", staticHandler(*webDir))

	srv := &http.Server{
		Addr:              *addr,
		Handler:           withLogging(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("指针手势冲突协调器已启动: http://%s/", *addr)
		log.Printf("本地模拟上游（仅 127.0.0.1）: %s", upstream.BaseURL())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP 服务失败: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	log.Printf("收到退出信号，正在关闭…")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("关闭超时: %v", err)
	}
}

func staticHandler(webDir string) http.Handler {
	if webDir != "" {
		if info, err := os.Stat(webDir); err == nil && info.IsDir() {
			log.Printf("从磁盘读取前端资源: %s", webDir)
			return http.FileServer(http.Dir(webDir))
		}
		log.Printf("web-dir %q 不可用，回退内嵌资源", webDir)
	}
	dist, err := fs.Sub(web.Assets(), ".")
	if err != nil {
		log.Fatalf("内嵌资源读取失败: %v", err)
	}
	return http.FileServer(http.FS(dist))
}

func withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		if r.URL.Path != "/api/health" {
			log.Printf("%s %s -> %d (%dms)", r.Method, r.URL.RequestURI(), sw.status, time.Since(start).Milliseconds())
		}
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}
