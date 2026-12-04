package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"placeholderchecker/internal/server"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	webDir := flag.String("web", "web", "前端静态文件目录")
	flag.Parse()

	store := server.NewSessionStore()
	mux := http.NewServeMux()
	mux.Handle("/api/", server.New(store).Handler())

	if _, err := os.Stat(*webDir); err == nil {
		fileServer := http.FileServer(http.Dir(filepath.Clean(*webDir)))
		mux.Handle("/", fileServer)
		log.Printf("前端目录 %s 已挂载", *webDir)
	}

	log.Printf("翻译占位符语义检查器监听 %s", *addr)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}
