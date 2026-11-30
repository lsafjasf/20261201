// Command docdiff serves the Markdown version comparison web application.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"docdiff/internal/model"
	"docdiff/internal/notes"
	"docdiff/internal/server"
)

func main() {
	port := envOr("PORT", "8080")
	dataDir := envOr("DATA_DIR", "data")

	store, err := notes.NewStore(dataDir)
	if err != nil {
		log.Fatalf("notes store: %v", err)
	}

	mockModel := model.NewMock()
	var modelClient model.Client = mockModel
	if baseURL := os.Getenv("MODEL_BASE_URL"); baseURL != "" {
		httpClient, err := model.NewHTTPClient(baseURL, envOr("MODEL_NAME", model.MockName))
		if err != nil {
			log.Fatalf("model configuration: %v", err)
		}
		modelClient = httpClient
		log.Printf("using loopback HTTP mock model at %s", baseURL)
	} else {
		log.Printf("using in-process local mock model")
	}

	mux, err := server.NewMux(server.Deps{
		Model:       modelClient,
		Notes:       store,
		MockHandler: model.MockHTTPHandler(mockModel),
	})
	if err != nil {
		log.Fatalf("build router: %v", err)
	}

	httpServer := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("docdiff listening on http://127.0.0.1:%s", port)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
