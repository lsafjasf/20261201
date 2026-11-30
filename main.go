package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"

	"freshness/internal/httpapi"
	"freshness/internal/service"
	"freshness/internal/store"
)

//go:embed web/*
var webFS embed.FS

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataPath := flag.String("data", "data/freshness.json", "JSON 数据文件路径")
	flag.Parse()

	st, err := store.Load(*dataPath)
	if err != nil {
		log.Fatalf("加载数据失败: %v", err)
	}
	svc := service.New(st)
	if err := svc.RecomputeAll(); err != nil {
		log.Fatalf("初始化状态失败: %v", err)
	}

	mux := http.NewServeMux()
	mux.Handle("/api/", httpapi.New(svc).Routes())

	static, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("/", http.FileServer(http.FS(static)))

	log.Printf("知识条目新鲜度服务已启动: http://localhost%s", *addr)
	log.Printf("数据文件: %s", *dataPath)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}
