// Command orientation-controller runs the Screen Orientation Response
// Controller (屏幕方向响应控制器): it serves the local demo page and the
// controlled orientation samples / batch / audit-log APIs.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"orientation-demo/internal/orientation"
	"orientation-demo/web"
)

func main() {
	defaultAddr := "127.0.0.1:18765"
	if envAddr := os.Getenv("ORIENTATION_ADDR"); envAddr != "" {
		defaultAddr = envAddr
	}
	addr := flag.String("addr", defaultAddr, "HTTP listen address")
	dataDir := flag.String("data-dir", "data", "directory for the JSONL operation log (empty = in-memory)")
	flag.Parse()

	ctrl, err := orientation.NewController(*dataDir)
	if err != nil {
		log.Fatalf("init controller: %v", err)
	}
	defer func() { _ = ctrl.Close() }()

	server := orientation.NewServer(ctrl, web.Assets)
	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           orientation.LoggingMiddleware(server.Handler()),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("屏幕方向响应控制器启动：http://%s", *addr)
		log.Printf("本地演示页：http://%s/ ；受控样例：http://%s/api/orientation/samples", *addr, *addr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server: %v", err)
		}
	}()

	<-stop
	log.Printf("收到退出信号，正在优雅关闭…")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		log.Printf(" graceful shutdown failed: %v", err)
	}
	log.Printf("已关闭")
}
