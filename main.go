package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"time"
)

//go:embed web
var webAssets embed.FS

func main() {
	address := flag.String("addr", ":8080", "HTTP 监听地址")
	dataDir := flag.String("data", "data", "JSON 数据目录")
	flag.Parse()

	store, err := NewStore(*dataDir)
	if err != nil {
		log.Fatalf("加载退款审核数据: %v", err)
	}
	created, err := store.InitializeReviews("系统初始化")
	if err != nil {
		log.Fatalf("初始化审核版本: %v", err)
	}
	if created > 0 {
		log.Printf("已初始化 %d 个订单的首次审核版本", created)
	}

	webRoot, err := fs.Sub(webAssets, "web")
	if err != nil {
		log.Fatalf("加载前端资源: %v", err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/", NewAPI(store))
	mux.Handle("/", http.FileServer(http.FS(webRoot)))

	server := &http.Server{
		Addr:              *address,
		Handler:           logRequests(securityHeaders(mux)),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("退款审核工作台已启动: http://localhost%s", *address)
	if err := server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("X-Content-Type-Options", "nosniff")
		writer.Header().Set("X-Frame-Options", "DENY")
		writer.Header().Set("Referrer-Policy", "same-origin")
		writer.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'self'; img-src 'self' data:")
		next.ServeHTTP(writer, request)
	})
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		startedAt := time.Now()
		next.ServeHTTP(writer, request)
		log.Printf("%s %s %s", request.Method, request.URL.Path, time.Since(startedAt).Round(time.Millisecond))
	})
}
