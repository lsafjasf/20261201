// Command kbqa serves an enterprise knowledge-base Q&A web app. All state
// lives in JSON files under the data directory; the "model" is a local
// deterministic mock and no external service is required.
package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"

	"kbqa/internal/api"
	"kbqa/internal/model"
	"kbqa/internal/store"
)

//go:embed web
var webFS embed.FS

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "data", "directory for JSON state")
	flag.Parse()

	db, err := store.Open(*dataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}

	staticRoot, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("static fs: %v", err)
	}

	server := &api.Server{
		DB:     db,
		Model:  model.NewEngine(),
		Static: http.FileServerFS(staticRoot),
	}

	log.Printf("knowledge-base Q&A listening on http://localhost%s", *addr)
	if err := http.ListenAndServe(*addr, server.NewRouter()); err != nil {
		log.Fatal(err)
	}
}
