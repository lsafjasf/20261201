package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

//go:embed web/*
var webFiles embed.FS

func main() {
	storePath := envOr("DATA_FILE", "data/store.json")
	addr := envOr("ADDR", "")
	if addr == "" {
		addr = ":" + envOr("PORT", "8080")
	}

	app, err := newApp(storePath)
	if err != nil {
		log.Fatal(err)
	}
	api := &API{app: app}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/bootstrap", api.bootstrap)
	mux.HandleFunc("POST /api/documents/{id}/analyze", api.analyze)
	mux.HandleFunc("POST /api/documents/{id}/apply", api.apply)
	mux.HandleFunc("POST /api/documents/{id}/checkout", api.checkout)
	mux.HandleFunc("PUT /api/documents/{id}/source", api.updateSource)

	assets, err := fs.Sub(webFiles, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("GET /", http.FileServer(http.FS(assets)))

	server := &http.Server{
		Addr:              addr,
		Handler:           securityHeaders(mux),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("tonework listening on http://localhost%s", addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
