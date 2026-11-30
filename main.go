package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"mailtopic/internal/server"
	"mailtopic/internal/store"
)

//go:embed static
var assets embed.FS

func main() {
	address := flag.String("addr", ":8080", "HTTP listen address")
	dataPath := flag.String("data", "data/store.json", "JSON data file")
	flag.Parse()

	data, err := store.Open(*dataPath)
	if err != nil {
		log.Fatalf("open data store: %v", err)
	}
	staticAssets, err := fs.Sub(assets, "static")
	if err != nil {
		log.Fatalf("open static assets: %v", err)
	}

	httpServer := &http.Server{
		Addr:              *address,
		Handler:           server.New(data, staticAssets),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("mail topic assistant listening on http://localhost%s", *address)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("serve: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}
