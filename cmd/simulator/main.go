// 数据模拟器：为“长说明渐进展开器”按调用先后返回记录，异常时给出原因。
// 同时本地托管设置页静态资源；帮助内容与配置全部来自本地。
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net/http"
	"strconv"
	"strings"

	"uid5-0056/internal/helpdata"
)

type server struct {
	store *helpdata.Store
	mux   *http.ServeMux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	var ae *helpdata.APIError
	if errors.As(err, &ae) {
		writeJSON(w, http.StatusUnprocessableEntity, ae)
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]string{"reason": err.Error()})
}

func (s *server) routes() {
	// 渐进展开器按调用先后取下一条记录。
	s.mux.HandleFunc("POST /api/help/next", func(w http.ResponseWriter, r *http.Request) {
		rec, err := s.store.Next()
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, rec)
	})

	// 单字段说明；?version=N 取历史版本用于冲突并列核查。
	s.mux.HandleFunc("GET /api/help/field/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/api/help/field/")
		version := 0
		if q := r.URL.Query().Get("version"); q != "" {
			n, convErr := strconv.Atoi(q)
			if convErr != nil || n < 1 {
				writeJSON(w, http.StatusBadRequest, map[string]string{
					"reason": "version 参数必须是正整数",
				})
				return
			}
			version = n
		}
		rec, rv, err := s.store.Field(id, version)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"fieldId":  rec.FieldID,
			"label":    rec.Label,
			"versions": rec.SortedVersions(),
			"current":  rec.Latest().Version,
			"record":   rv,
		})
	})

	// 本地搜索索引（当前版本），搜索行为本身在前端本地完成。
	s.mux.HandleFunc("GET /api/help/index", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.store.Index())
	})

	// 调用日志：核查“按调用先后返回记录”。
	s.mux.HandleFunc("GET /api/help/events", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.store.Events())
	})

	// 模拟内容版本更新，用于验证旧搜索命中重验与冲突并列。
	s.mux.HandleFunc("POST /api/help/bump/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/api/help/bump/")
		var rv helpdata.RecordVersion
		if err := json.NewDecoder(r.Body).Decode(&rv); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"reason": "请求体不是合法的 RecordVersion JSON"})
			return
		}
		if err := s.store.BumpVersion(id, rv); err != nil {
			writeErr(w, err)
			return
		}
		rec, _, _ := s.store.Field(id, 0)
		writeJSON(w, http.StatusOK, rec)
	})
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8787", "监听地址")
	webDir := flag.String("web", "web", "静态资源目录")
	flag.Parse()

	store, err := helpdata.Seed()
	if err != nil {
		log.Fatalf("初始化本地帮助数据失败: %v", err)
	}
	s := &server{store: store, mux: http.NewServeMux()}
	s.routes()
	s.mux.Handle("/", http.FileServer(http.Dir(*webDir)))

	log.Printf("长说明数据模拟器已启动: http://%s （静态目录 %s）", *addr, *webDir)
	log.Fatal(http.ListenAndServe(*addr, s.mux))
}
