package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	addr := envOr("ADDR", ":8080")
	dataPath := envOr("DATA_PATH", "data/store.json")
	webDir := envOr("WEB_DIR", "web")

	store, err := OpenStore(mustAbs(dataPath), NewMockModel())
	if err != nil {
		log.Fatalf("打开数据文件失败: %v", err)
	}
	server := NewServer(store, mustAbs(webDir))
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 8 * time.Second,
		IdleTimeout:       70 * time.Second,
	}

	go func() {
		log.Printf("知识缺口雷达已启动 · http://localhost%s · data=%s", addr, mustAbs(dataPath))
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}

func envOr(key, fallbackValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallbackValue
}
