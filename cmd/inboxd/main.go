// Command inboxd runs the inbox auto-classification server. All data lives
// under -data (default ./data): a JSON state file plus inbox/archive files.
package main

import (
	"flag"
	"log"
	"net/http"
	"path/filepath"

	"inbox/internal/archive"
	"inbox/internal/httpapi"
	"inbox/internal/service"
	"inbox/internal/store"
)

func main() {
	dataDir := flag.String("data", "data", "directory for state and payload files")
	addr := flag.String("addr", ":8080", "HTTP listen address")
	webDir := flag.String("web", "web", "directory containing the static frontend")
	flag.Parse()

	statePath := filepath.Join(*dataDir, "state.json")
	st, err := store.Open(statePath)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	fs := archive.NewFS(*dataDir)
	svc := service.New(st, fs)

	handler := httpapi.New(svc, *webDir)

	log.Printf("inboxd listening on %s (data=%s, static=%s)", *addr, *dataDir, *webDir)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatal(err)
	}
}
