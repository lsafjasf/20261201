package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"contentreview/internal/contentreview"
	"contentreview/internal/httpapi"
)

func main() {
	addr := flag.String("addr", envOr("ADDR", ":8080"), "HTTP listen address")
	rulesPath := flag.String("rules", envOr("RULES_FILE", "data/rules.json"), "rule catalog JSON path")
	statePath := flag.String("state", envOr("STATE_FILE", "data/state.json"), "review state JSON path")
	seedPath := flag.String("seed", envOr("SEED_FILE", "data/articles.json"), "initial article JSON path")
	webDir := flag.String("web", envOr("WEB_DIR", "web"), "static web directory")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	service, err := contentreview.OpenService(*rulesPath, *statePath, *seedPath)
	if err != nil {
		logger.Error("initialize service", "error", err)
		os.Exit(1)
	}
	handler := httpapi.New(service, *webDir, logger)
	server := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       20 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	shutdownSignal, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-shutdownSignal.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			logger.Error("shutdown server", "error", err)
		}
	}()

	logger.Info("content review server started", "addr", *addr, "rules", *rulesPath, "state", *statePath)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("serve", "error", err)
		os.Exit(1)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
