package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"shortcut-hinter/internal/engine"
	"shortcut-hinter/internal/server"
	"shortcut-hinter/internal/version"
	"shortcut-hinter/store"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8725", "本地监听地址")
	dataDir := flag.String("data", "data", "本地数据目录（界面与布局数据均保存在此）")
	webDir := flag.String("web", "web", "本地界面静态资源目录")
	flag.Parse()

	st := store.New(*dataDir)
	layouts, err := st.LoadLayouts()
	if err != nil {
		log.Fatalf("加载布局失败: %v", err)
	}
	keymap, err := st.LoadKeymap()
	if err != nil {
		log.Fatalf("加载键位映射失败: %v", err)
	}
	reserved, err := st.LoadReserved()
	if err != nil {
		log.Fatalf("加载保留键失败: %v", err)
	}
	messages, err := st.LoadMessages()
	if err != nil {
		log.Fatalf("加载多语言字典失败: %v", err)
	}
	state := st.LoadState()

	eng := engine.New(layouts, keymap, reserved, messages, state.HintOverrides)
	srv := server.New(eng, st)

	mux := http.NewServeMux()
	mux.Handle("/api/v1/", srv.Routes())
	mux.Handle("/", http.FileServer(http.Dir(filepath.Clean(*webDir))))

	log.Printf("%s %s (api %s) 监听 http://%s，数据目录 %s",
		version.ServiceName, version.Version, version.APIVersion, *addr, *dataDir)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Printf("服务退出: %v", err)
		os.Exit(1)
	}
}
