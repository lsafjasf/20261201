package main

import (
	"context"
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

//go:embed web/*
var webFiles embed.FS

func main() {
	listen := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "data", "JSON data directory")
	flag.Parse()

	store, err := NewStore(*dataDir)
	if err != nil {
		log.Fatalf("初始化数据失败: %v", err)
	}
	webRoot, err := fs.Sub(webFiles, "web")
	if err != nil {
		log.Fatalf("加载前端资源失败: %v", err)
	}
	handler := newAPIHandler(store, http.FileServer(http.FS(webRoot)))
	server := &http.Server{
		Addr:              *listen,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()

	displayAddress := *listen
	if strings.HasPrefix(displayAddress, ":") {
		displayAddress = "localhost" + displayAddress
	}
	log.Printf("异议应答工作台已启动: http://%s", displayAddress)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
