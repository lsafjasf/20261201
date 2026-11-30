package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	st, err := newStore("data")
	if err != nil {
		log.Fatalf("初始化存储失败: %v", err)
	}
	sv := &server{st: st}

	mux := http.NewServeMux()
	mux.Handle("/api/", sv.routes())
	mux.Handle("/", http.FileServer(http.Dir("static")))

	addr := ":8080"
	if p := os.Getenv("PORT"); p != "" {
		addr = ":" + p
	}
	log.Printf("销售话术改写系统已启动: http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
