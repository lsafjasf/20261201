package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
)

func main() {
	dataPath := envOr("DATA_PATH", filepath.Join("data", "store.json"))
	addr := envOr("ADDR", ":8080")

	store, err := openStore(dataPath)
	if err != nil {
		log.Fatalf("打开数据文件失败: %v", err)
	}
	if len(store.data.Sources) == 0 {
		seed, err := os.ReadFile(filepath.Join("data", "sources.seed.json"))
		if err != nil {
			log.Fatalf("读取种子数据失败: %v", err)
		}
		if err := json.Unmarshal(seed, &store.data.Sources); err != nil {
			log.Fatalf("解析种子数据失败: %v", err)
		}
		store.rebuild()
		if err := store.saveLocked(); err != nil {
			log.Fatalf("写入初始数据失败: %v", err)
		}
		log.Printf("已从种子数据初始化 %s", dataPath)
	}

	srv := &server{store: store}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/timeline", srv.handleTimeline)
	mux.HandleFunc("POST /api/reorder", srv.handleReorder)
	mux.HandleFunc("POST /api/rationales", srv.handleRationale)
	mux.HandleFunc("DELETE /api/rationales", srv.handleRationale)
	mux.HandleFunc("GET /api/rationales", srv.handleRationales)
	mux.HandleFunc("POST /api/resolve-date", srv.handleResolveDate)
	mux.HandleFunc("GET /api/adjustments", srv.handleAdjustments)
	mux.HandleFunc("POST /api/adjustments/revert", srv.handleRevert)
	mux.HandleFunc("POST /api/rebuild", srv.handleRebuild)
	mux.Handle("/", http.FileServer(http.Dir("static")))

	log.Printf("决策回溯服务已启动: http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
