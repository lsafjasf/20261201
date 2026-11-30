package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
)

func main() {
	dataDir := envOr("DATA_DIR", "data")
	for _, sub := range []string{"datasets", "sessions", "results"} {
		if err := os.MkdirAll(filepath.Join(dataDir, sub), 0o755); err != nil {
			log.Fatalf("create data dir: %v", err)
		}
	}

	store := NewStore(dataDir)
	srv := NewServer(store)

	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)
	mux.Handle("/", http.FileServer(http.Dir("static")))

	addr := envOr("ADDR", ":8080")
	log.Printf("csvinsight listening on %s (data dir: %s)", addr, dataDir)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
