package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"eventprep/internal/assistant"
	"eventprep/internal/domain"
	"eventprep/internal/httpapi"
	"eventprep/internal/store"
)

func main() {
	var (
		addr          = flag.String("addr", envOr("ADDR", ":8080"), "HTTP listen address")
		dataFile      = flag.String("data", envOr("DATA_FILE", "data/runs.json"), "persistent run JSON file")
		roomsFile     = flag.String("rooms", envOr("ROOMS_FILE", "data/rooms.json"), "mock room catalog")
		materialsFile = flag.String("materials", envOr("MATERIALS_FILE", "data/materials.json"), "mock material catalog")
	)
	flag.Parse()

	var rooms []domain.Room
	if err := readJSON(*roomsFile, &rooms); err != nil {
		log.Fatalf("load rooms: %v", err)
	}
	var materials []domain.MaterialSpec
	if err := readJSON(*materialsFile, &materials); err != nil {
		log.Fatalf("load materials: %v", err)
	}
	if len(rooms) == 0 || len(materials) == 0 {
		log.Fatal("mock catalogs must not be empty")
	}

	runStore, err := store.Open(*dataFile)
	if err != nil {
		log.Fatalf("open run store: %v", err)
	}
	service := assistant.NewService(runStore, rooms, materials)
	server := &http.Server{
		Addr:              *addr,
		Handler:           httpapi.New(service),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()

	log.Printf("Morrow event preparation assistant listening on http://localhost%s", displayAddr(*addr))
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("serve: %v", err)
	}
}

func readJSON(path string, target any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func displayAddr(addr string) string {
	if len(addr) > 0 && addr[0] == ':' {
		return addr
	}
	return "/" + addr
}
