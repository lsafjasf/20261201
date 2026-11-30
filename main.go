package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"handover/internal/api"
	"handover/internal/store"
)

func main() {
	addr := flag.String("addr", envOr("ADDR", ":8080"), "HTTP 监听地址")
	dataPath := flag.String("data", envOr("DATA_FILE", "data/handover.json"), "JSON 数据文件路径")
	webDir := flag.String("web", envOr("WEB_DIR", "web"), "前端静态资源目录")
	flag.Parse()

	if _, err := os.Stat(*dataPath); os.IsNotExist(err) {
		log.Printf("数据文件不存在，写入种子数据: %s", *dataPath)
		if err := store.Seed(*dataPath); err != nil {
			log.Fatalf("初始化种子数据失败: %v", err)
		}
	}

	st, err := store.Open(*dataPath)
	if err != nil {
		log.Fatalf("打开数据文件失败: %v", err)
	}

	srv := api.New(st)
	mux := srv.Mux
	mux.Handle("GET /", http.FileServer(http.Dir(filepath.Clean(*webDir))))

	log.Printf("升级工单交接服务已启动: http://localhost%s", *addr)
	if err := http.ListenAndServe(*addr, logRequests(mux)); err != nil {
		log.Fatal(err)
	}
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
		log.Printf("%s %s", r.Method, r.URL.RequestURI())
	})
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
