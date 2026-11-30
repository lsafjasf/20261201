package main

import (
	"flag"
	"log"
	"net/http"

	"notemerger/internal/server"
	"notemerger/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataFile := flag.String("data", "data/notemerger.json", "JSON 数据文件路径")
	staticDir := flag.String("static", "web/static", "前端静态文件目录")
	flag.Parse()

	st := store.New(*dataFile)
	if err := st.Load(); err != nil {
		log.Fatalf("加载数据失败: %v", err)
	}

	mux := http.NewServeMux()
	mux.Handle("/api/", http.StripPrefix("/api", server.New(st).Handler()))
	mux.Handle("/", http.FileServer(http.Dir(*staticDir)))

	log.Printf("研究笔记合并工具已启动: http://localhost%s", *addr)
	log.Printf("数据文件: %s（原始笔记只追加、永不被合并流程覆盖）", *dataFile)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}
