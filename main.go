package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"

	"policy-diff/internal/api"
	"policy-diff/internal/model"
	"policy-diff/internal/seed"
	"policy-diff/internal/store"
)

//go:embed web
var webFS embed.FS

//go:embed samples
var sampleFS embed.FS

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataDir := flag.String("data", "data", "JSON 数据目录")
	modelEndpoint := flag.String("model-endpoint", "",
		"模型服务地址；为空使用进程内本地 mock，可填 /v1/chat/completions 走本地 mock HTTP 接口")
	flag.Parse()

	storage, err := store.New(*dataDir)
	if err != nil {
		log.Fatalf("初始化数据目录失败: %v", err)
	}

	oldSample := mustRead(sampleFS, "samples/sample_old.txt")
	newSample := mustRead(sampleFS, "samples/sample_new.txt")
	if err := seed.SeedIfEmpty(storage,
		"员工考勤与请假管理制度（2023版）", oldSample,
		"员工考勤与请假管理制度（2025版）", newSample); err != nil {
		log.Fatalf("写入示例数据失败: %v", err)
	}

	endpoint := *modelEndpoint
	if endpoint == "/v1/chat/completions" || endpoint == "mock" {
		endpoint = ""
	}
	modelClient := model.NewClient(endpoint)

	staticSub, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("加载静态资源失败: %v", err)
	}

	handler := &api.Handler{
		Store:  storage,
		Model:  modelClient,
		Static: http.FileServer(http.FS(staticSub)),
	}

	mux := handler.Mux()
	mux.HandleFunc("POST /v1/chat/completions", model.MockChatCompletions)

	log.Printf("制度文件对照工具已启动: http://localhost%s", *addr)
	log.Printf("数据目录: %s；模型模式: %s", *dataDir, modelMode(endpoint))
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}

func modelMode(endpoint string) string {
	if endpoint == "" {
		return "进程内本地 mock（另提供 /v1/chat/completions HTTP mock）"
	}
	return endpoint
}

func mustRead(fsys embed.FS, name string) string {
	data, err := fsys.ReadFile(name)
	if err != nil {
		log.Fatalf("读取嵌入文件 %s 失败: %v", name, err)
	}
	return string(data)
}
