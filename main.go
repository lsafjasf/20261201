package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"

	"citationdesk/internal/api"
	"citationdesk/internal/store"
	"citationdesk/internal/verify"
)

//go:embed web/*
var webFiles embed.FS

func main() {
	dataPath := envOr("DATA_PATH", "data/report.json")
	seedPath := envOr("SEED_PATH", "data/seed.json")
	port := envOr("PORT", "8080")

	repository, err := store.Open(dataPath, seedPath)
	if err != nil {
		log.Fatalf("open workspace: %v", err)
	}
	engine := verify.NewEngine()
	handler := api.New(repository, engine)

	staticRoot, err := fs.Sub(webFiles, "web")
	if err != nil {
		log.Fatalf("load web assets: %v", err)
	}
	index, err := fs.ReadFile(staticRoot, "index.html")
	if err != nil {
		log.Fatalf("load index: %v", err)
	}

	staticHandler := http.StripPrefix("/static/", http.FileServer(http.FS(staticRoot)))
	rootHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case len(r.URL.Path) >= 5 && r.URL.Path[:5] == "/api/":
			handler.ServeHTTP(w, r)
		case len(r.URL.Path) >= 8 && r.URL.Path[:8] == "/static/":
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			staticHandler.ServeHTTP(w, r)
		case r.URL.Path == "/" && (r.Method == http.MethodGet || r.Method == http.MethodHead):
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.WriteHeader(http.StatusOK)
			if r.Method == http.MethodGet {
				_, _ = w.Write(index)
			}
		default:
			http.NotFound(w, r)
		}
	})

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           rootHandler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("Citation Desk listening on http://localhost:%s", port)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
