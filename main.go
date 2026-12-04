// Command linguasort runs the local language-aware search/sort simulator.
package main

import (
	"log"
	"net/http"
	"os"

	"linguasort/internal/httpapi"
)

func main() {
	addr := ":8080"
	if port := os.Getenv("PORT"); port != "" {
		addr = ":" + port
	}
	log.Printf("语言感知搜索排序台（纯本地模拟器，无外部服务）监听 http://localhost%s", addr)
	if err := http.ListenAndServe(addr, httpapi.NewMux()); err != nil {
		log.Fatal(err)
	}
}
