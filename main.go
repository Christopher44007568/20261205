package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"fontfallback/internal/api"
	"fontfallback/internal/manifest"
	"fontfallback/internal/store"
)

//go:embed web
var webAssets embed.FS

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func main() {
	addr := flag.String("addr", envOr("ADDR", ":18009"), "HTTP listen address")
	dataDir := flag.String("data-dir", envOr("DATA_DIR", "data"), "directory containing font-manifest.json and test-strings.json")
	webDir := flag.String("web-dir", envOr("WEB_DIR", "web"), "directory containing index.html; falls back to embedded web assets")
	runDir := flag.String("run-dir", envOr("RUN_DIR", filepath.Join("var", "font-fallback-runs")), "directory for persisted fallback runs")
	artifactDir := flag.String("artifact-dir", envOr("ARTIFACT_DIR", filepath.ToSlash(filepath.Join("var", "font-fallback-runs"))), "artifact path prefix shown in proofs")
	flag.Parse()

	bundle, err := manifest.Load(*dataDir)
	if err != nil {
		log.Fatalf("加载本地字体清单失败（保留现有上下文前请检查 %s）: %v", *dataDir, err)
	}
	runStore, err := store.New(*runDir, *artifactDir)
	if err != nil {
		log.Fatalf("初始化落盘存储失败: %v", err)
	}
	var webHandler http.Handler
	if info, err := os.Stat(filepath.Join(*webDir, "index.html")); err == nil && !info.IsDir() {
		log.Printf("前端静态目录: %s", *webDir)
		webHandler = http.FileServer(http.Dir(*webDir))
	} else {
		webSub, err := fs.Sub(webAssets, "web")
		if err != nil {
			log.Fatalf("加载内嵌前端失败: %v", err)
		}
		log.Printf("前端使用内嵌资源（%s 不可用）", *webDir)
		webHandler = http.FileServer(http.FS(webSub))
	}
	handler := api.NewServer(bundle, runStore, webHandler).Routes()
	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	serverErrors := make(chan error, 1)
	go func() {
		log.Printf("字体回退检查器启动: http://localhost%s data=%s runs=%s", *addr, *dataDir, *runDir)
		serverErrors <- httpServer.ListenAndServe()
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	select {
	case err := <-serverErrors:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP 服务失败: %v", err)
		}
	case sig := <-stop:
		log.Printf("收到信号 %s，正在关闭", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(ctx); err != nil {
			log.Printf("优雅关闭失败: %v", err)
		}
	}
}
