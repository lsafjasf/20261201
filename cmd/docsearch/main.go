// Command docsearch runs the local document retrieval web app.
//
// By default it also starts an in-process OpenAI-compatible mock model
// endpoint (see -mock-addr), so the whole pipeline works offline.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"docsearch/internal/mockllm"
	"docsearch/internal/store"
	"docsearch/internal/web"
)

func main() {
	addr := flag.String("addr", ":8080", "检索服务监听地址")
	dataDir := flag.String("data", "./data", "JSON 状态文件目录")
	mockAddr := flag.String("mock-addr", "127.0.0.1:18081", "内置 mock 模型监听地址，传空则不启动")
	mockOnly := flag.Bool("mock-only", false, "仅启动 mock 模型服务（独立部署时使用）")
	flag.Parse()

	if *mockOnly {
		runMockOnly(*mockAddr)
		return
	}

	st, err := store.New(*dataDir)
	if err != nil {
		log.Fatalf("初始化存储失败: %v", err)
	}

	modelURL := ""
	if *mockAddr != "" {
		modelURL = "http://" + *mockAddr
		go func() {
			log.Printf("mock 模型服务监听 http://%s", *mockAddr)
			if err := http.ListenAndServe(*mockAddr, mockllm.Handler()); err != nil {
				log.Printf("mock 模型服务退出: %v", err)
			}
		}()
	}

	app := web.NewApp(st, mockllm.MockModel)
	ensureDefaultModel(st, modelURL, mockllm.MockModel)

	router, err := app.Router()
	if err != nil {
		log.Fatalf("构建路由失败: %v", err)
	}
	srv := &http.Server{
		Addr:              *addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("检索服务监听 http://%s，数据目录 %s", *addr, *dataDir)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("服务异常: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	log.Println("正在关闭服务…")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("关闭超时: %v", err)
	}
	log.Println("已退出")
}

func runMockOnly(addr string) {
	if addr == "" {
		log.Fatal("--mock-only 需要同时指定 --mock-addr")
	}
	log.Printf("独立 mock 模型服务监听 http://%s", addr)
	if err := http.ListenAndServe(addr, mockllm.Handler()); err != nil {
		log.Fatal(err)
	}
}

func ensureDefaultModel(st *store.Store, url, model string) {
	cfg, err := st.LoadConfig()
	if err != nil {
		return
	}
	if cfg.ModelURL == "" && url != "" {
		cfg.ModelURL = url
		cfg.Model = model
		cfg.UpdatedAt = time.Now().Format(time.RFC3339)
		if err := st.SaveConfig(cfg); err != nil {
			log.Printf("写入默认模型配置失败: %v", err)
		}
	}
}
