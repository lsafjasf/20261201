package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"tablestill/internal/app"
)

//go:embed web
var embeddedWeb embed.FS

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	seedPath := flag.String("seed", "data/documents.json", "mock document and parser input")
	statePath := flag.String("state", "data/state.json", "JSON state file")
	flag.Parse()

	seed, err := app.LoadSeed(*seedPath)
	if err != nil {
		log.Fatal(err)
	}
	service, err := app.OpenService(seed, *statePath)
	if err != nil {
		log.Fatal(err)
	}
	webFiles, err := fs.Sub(embeddedWeb, "web")
	if err != nil {
		log.Fatal(err)
	}

	server := &http.Server{
		Addr:              *addr,
		Handler:           app.NewHandler(service, webFiles),
		ReadHeaderTimeout: 5 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()

	fmt.Printf("表格提取审核台已启动: http://localhost%s\n", *addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
