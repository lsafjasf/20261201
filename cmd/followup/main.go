package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"path/filepath"

	"followup/internal/engine"
	"followup/internal/httpapi"
	"followup/internal/seed"
	"followup/internal/store"
)

//go:embed all:web
var webFS embed.FS

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataDir := flag.String("data", "data", "JSON 数据文件目录")
	flag.Parse()

	data, err := seed.Load()
	if err != nil {
		log.Fatalf("加载 mock 数据失败: %v", err)
	}
	storage, err := store.Open(filepath.Join(*dataDir), data)
	if err != nil {
		log.Fatalf("打开数据存储失败: %v", err)
	}
	eng := engine.New(storage)

	staticSub, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	server := httpapi.New(storage, eng)
	handler := server.Handler(http.FileServer(http.FS(staticSub)))

	log.Printf("客户跟进建议服务已启动: http://localhost%s", *addr)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatal(err)
	}
}
