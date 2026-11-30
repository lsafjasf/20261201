package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"socialcopy/internal/api"
	"socialcopy/internal/mockgen"
	"socialcopy/internal/rules"
	"socialcopy/internal/service"
	"socialcopy/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "data", "directory containing JSON data")
	webDir := flag.String("web", "web", "directory containing static assets")
	seedDemo := flag.Bool("seed-demo", true, "create a demo campaign when storage is empty")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(*addr, *dataDir, *webDir, *seedDemo, logger); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(addr, dataDir, webDir string, seedDemo bool, logger *slog.Logger) error {
	rulesPath := filepath.Join(dataDir, "rules.json")
	campaignsPath := filepath.Join(dataDir, "campaigns.json")

	book, err := rules.Load(rulesPath)
	if err != nil {
		return err
	}
	storage, err := store.Open(campaignsPath)
	if err != nil {
		return err
	}
	svc := service.New(storage, book)
	if seedDemo && len(svc.List()) == 0 {
		if _, err := svc.Create(service.CreateInput{
			Title: "AirSip 冬季轻量计划",
			Brief: "面向早八通勤与健身人群，强调轻量、可核验参数和日常清洁。三条内容分别负责场景共鸣、参数核验与顾虑回应，不重复同一卖点。",
			Facts: mockgen.DefaultFacts(),
		}); err != nil {
			return err
		}
		logger.Info("seeded demo campaign")
	}

	handler := api.New(svc, webDir, logger)
	server := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()

	logger.Info("social copy studio listening", "addr", addr)
	err = server.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
