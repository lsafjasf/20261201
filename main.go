package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
)

type server struct {
	store     *Storage
	dataDir   string
	transFile string
}

func main() {
	dataDir := envOr("DATA_DIR", "data")
	st, err := OpenStorage(dataDir)
	if err != nil {
		log.Fatal(err)
	}
	s := &server{store: st, dataDir: dataDir, transFile: filepath.Join(dataDir, "transcript.txt")}
	if _, err := os.Stat(s.transFile); os.IsNotExist(err) {
		if err := os.WriteFile(s.transFile, []byte(sampleTranscript), 0o644); err != nil {
			log.Fatal(err)
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("GET /api/transcript", s.handleGetTranscript)
	mux.HandleFunc("PUT /api/transcript", s.handlePutTranscript)
	mux.HandleFunc("POST /api/extract", s.handleExtract)
	mux.HandleFunc("POST /api/items/{id}/confirm", s.handleConfirm)
	mux.HandleFunc("POST /api/pending/{id}/resolve", s.handleResolve)
	mux.HandleFunc("GET /api/versions/{id}", s.handleVersion)
	mux.Handle("/", http.FileServer(http.Dir("static")))

	addr := envOr("ADDR", ":8080")
	log.Printf("listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

const sampleTranscript = `项目周会 2026-12-01
张伟: 我们过一下本周的行动项。
- 整理客户反馈报告 @李娜 2026-12-05
- 修复登录页样式问题 @王强 2026-12-03
TODO: 更新部署文档 @赵敏
李娜: 反馈报告我周三前给到。
- 整理客户反馈报告 @李娜 2026-12-05
王强: 样式问题我明天处理。`
