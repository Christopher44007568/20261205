package main

import (
	"log"
	"net/http"
)

func main() {
	store := NewStore()
	store.seed()
	srv := NewServer(store)
	log.Println("键盘演示动作编排器 listening on :18231")
	log.Fatal(http.ListenAndServe(":18231", srv))
}
