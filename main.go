package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"

	"summaryapp/internal/api"
	"summaryapp/internal/model"
	"summaryapp/internal/store"
)

//go:embed web
var webFS embed.FS

func main() {
	dataPath := envOr("DATA_FILE", "data/articles.json")
	addr := envOr("ADDR", ":8080")

	title, body := store.SeedArticle()
	seed := model.Article{
		ID:        "art-001",
		Title:     title,
		Body:      body,
		UpdatedAt: "",
		Summaries: map[model.SummaryLen]*model.Summary{},
	}

	st, err := store.Open(dataPath, seed)
	if err != nil {
		log.Fatalf("打开数据存储失败: %v", err)
	}
	service := api.NewService(st)
	if err := service.EnsureSummaries(); err != nil {
		log.Fatalf("初始化摘要失败: %v", err)
	}

	handler := api.NewHandler(service, st)
	mux := handler.Routes()

	staticRoot, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("GET /", http.FileServerFS(staticRoot))

	log.Printf("摘要工作台已启动: http://localhost%s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
