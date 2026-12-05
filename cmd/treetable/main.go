package main

import (
	"log"
	"net/http"
	"os"

	"treetable/internal/service"
	"treetable/internal/treetbl"
)

func demoNodes() []treetbl.Node {
	return []treetbl.Node{
		{ID: "org", ParentID: "", Name: "Acme 组织", Kind: "org"},
		{ID: "eng", ParentID: "org", Name: "工程部", Kind: "dept"},
		{ID: "sales", ParentID: "org", Name: "销售部", Kind: "dept"},
		{ID: "ops", ParentID: "org", Name: "运维部", Kind: "dept"},
		{ID: "eng-fe", ParentID: "eng", Name: "前端组", Kind: "team"},
		{ID: "eng-be", ParentID: "eng", Name: "后端组", Kind: "team"},
		{ID: "eng-qa", ParentID: "eng", Name: "测试组", Kind: "team"},
		{ID: "u1", ParentID: "eng-fe", Name: "陈晨", Kind: "user"},
		{ID: "u2", ParentID: "eng-fe", Name: "林晓", Kind: "user"},
		{ID: "u3", ParentID: "eng-be", Name: "王磊", Kind: "user"},
		{ID: "u4", ParentID: "eng-be", Name: "赵敏", Kind: "user"},
		{ID: "u5", ParentID: "eng-qa", Name: "孙浩", Kind: "user"},
		{ID: "u6", ParentID: "sales", Name: "周婷", Kind: "user"},
		{ID: "u7", ParentID: "ops", Name: "吴迪", Kind: "user"},
	}
}

func main() {
	store := treetbl.NewStore(demoNodes())
	mux := http.NewServeMux()
	service.New(store, mux)

	webDir := "./web"
	if _, err := os.Stat(webDir); err == nil {
		mux.Handle("GET /", http.FileServer(http.Dir(webDir)))
	}

	addr := ":8080"
	if p := os.Getenv("PORT"); p != "" {
		addr = ":" + p
	}
	log.Printf("tree table listening on http://localhost%s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
