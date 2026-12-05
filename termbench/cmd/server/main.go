package main

import (
	"io/fs"
	"log"
	"net/http"
	"os"

	"termbench/internal/httpapi"
	"termbench/internal/seed"
	"termbench/internal/service"
	"termbench/internal/store"
	"termbench/web"
)

func main() {
	addr := os.Getenv("TERMBENCH_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	st := store.New()
	if err := seed.Load(st); err != nil {
		log.Fatalf("种子数据加载失败: %v", err)
	}
	svc := service.New(st)
	handler := httpapi.New(svc)

	mux := http.NewServeMux()
	mux.Handle("/api/", handler.Routes())

	static, err := fs.Sub(web.Files, ".")
	if err != nil {
		log.Fatalf("静态资源加载失败: %v", err)
	}
	mux.Handle("/", http.FileServerFS(static))

	log.Printf("术语冲突裁决台已启动: http://localhost%s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
