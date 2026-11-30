package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	store, err := LoadStore("data")
	if err != nil {
		log.Fatalf("load store: %v", err)
	}
	srv := &Server{store: store}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/documents", srv.handleListDocuments)
	mux.HandleFunc("GET /api/documents/{id}", srv.handleGetDocument)
	mux.HandleFunc("GET /api/context", srv.handleContext)
	mux.HandleFunc("POST /api/explain", srv.handleExplain)
	mux.HandleFunc("POST /api/explanations/{id}/pin", srv.handlePin)
	mux.HandleFunc("PUT /api/paragraphs", srv.handleEditParagraph)
	mux.Handle("/", http.FileServer(http.Dir("static")))

	addr := ":19377"
	if v := os.Getenv("ADDR"); v != "" {
		addr = v
	}
	log.Printf("listening on http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
