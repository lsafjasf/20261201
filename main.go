package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"churnlens/internal/api"
	"churnlens/internal/store"
)

//go:embed web/*
var webFiles embed.FS

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataDir := flag.String("data", "./data", "JSON 数据目录")
	flag.Parse()

	static, err := fs.Sub(webFiles, "web")
	if err != nil {
		log.Fatalf("加载前端资源失败: %v", err)
	}
	appStore, err := store.New(*dataDir)
	if err != nil {
		log.Fatalf("初始化数据存储失败: %v", err)
	}
	handler := api.New(appStore, static).Handler()

	server := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("服务器关闭失败: %v", err)
		}
	}()

	displayAddr := *addr
	if strings.HasPrefix(displayAddr, ":") {
		displayAddr = "localhost" + displayAddr
	}
	log.Printf("流失归因工作台已启动: http://%s", displayAddr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("启动服务器失败: %v", err)
	}
}
