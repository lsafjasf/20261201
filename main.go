// Command faqcluster runs the incremental FAQ clustering web app.
// Data is persisted as JSON files under -data (default ./data).
package main

import (
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"

	"faqcluster/internal/cluster"
	"faqcluster/internal/mock"
	"faqcluster/internal/server"
	"faqcluster/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	dataDir := flag.String("data", "data", "directory for JSON state files")
	flag.Parse()

	st, err := store.Open(*dataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	engine := cluster.New(st, mock.New())

	static, err := fs.Sub(os.DirFS("static"), ".")
	if err != nil {
		log.Fatalf("static assets: %v", err)
	}
	srv := server.New(engine, st, static)

	log.Printf("FAQ clustering app listening on http://localhost%s (data: %s)", *addr, *dataDir)
	log.Fatal(http.ListenAndServe(*addr, srv.Routes()))
}
