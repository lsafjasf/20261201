// Command feedbackbench 启动用户反馈聚类工作台。
// 仅依赖 Go 标准库：net/http 提供服务，JSON 文件负责持久化。
package main

import (
	"flag"
	"log"
	"net/http"

	"feedbackbench/internal/api"
	"feedbackbench/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataDir := flag.String("data", "./data", "JSON 存储目录")
	staticDir := flag.String("static", "./web", "前端静态资源目录")
	flag.Parse()

	st, err := store.New(*dataDir)
	if err != nil {
		log.Fatalf("初始化存储失败: %v", err)
	}

	mux := http.NewServeMux()
	mux.Handle("/api/", api.New(st))
	mux.Handle("/", http.FileServer(http.Dir(*staticDir)))

	log.Printf("用户反馈聚类工作台已启动: http://localhost%s", *addr)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatalf("服务退出: %v", err)
	}
}
