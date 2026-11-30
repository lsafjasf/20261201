package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"

	"callnotes/internal/server"
	"callnotes/internal/store"
)

//go:embed web
var webFiles embed.FS

func main() {
	dataPath := envOrDefault("CALLNOTES_DATA", "data/calls.json")
	address := envOrDefault("CALLNOTES_ADDR", ":8080")

	dataStore, err := store.New(dataPath)
	if err != nil {
		log.Fatal(err)
	}
	if err := dataStore.Seed(store.DemoCalls()); err != nil {
		log.Fatal(err)
	}

	public, err := fs.Sub(webFiles, "web")
	if err != nil {
		log.Fatal(err)
	}
	api := server.New(dataStore, http.FileServer(http.FS(public)))

	displayAddress := address
	if strings.HasPrefix(address, ":") {
		displayAddress = "localhost" + address
	}
	log.Printf("CallNotes running at http://%s (data: %s)", displayAddress, dataPath)
	if err := http.ListenAndServe(address, api.Handler()); err != nil {
		log.Fatal(err)
	}
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
