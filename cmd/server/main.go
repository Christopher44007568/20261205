// 阅读进度与返回点管理器 HTTP 数据服务。
//
// 默认把状态持久化到 ./testdata/rrm-state.json，重启后恢复提示仍能区分
// 已放弃位置，保证刷新/重启不会重复恢复。
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"readingreturn/rrm"
	"readingreturn/server"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	statePath := flag.String("state", "testdata/rrm-state.json", "JSON 状态文件路径")
	flag.Parse()

	store := rrm.NewFileStore(*statePath)
	mgr, err := rrm.NewManager(store, time.Now)
	if err != nil {
		log.Fatalf("init manager: %v", err)
	}
	srv := server.New(mgr)
	log.Printf("阅读进度与返回点管理器监听 %s，状态文件 %s", *addr, *statePath)
	if err := http.ListenAndServe(*addr, srv.Handler()); err != nil {
		log.Fatal(err)
	}
}
