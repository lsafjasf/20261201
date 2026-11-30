package main

import (
	"flag"
	"log"
	"net/http"

	"content-calendar/internal/api"
	"content-calendar/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataFile := flag.String("data", "data/calendar.json", "JSON storage file")
	webDir := flag.String("web", "web", "static frontend directory")
	flag.Parse()

	db, err := store.Open(*dataFile)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	handler := api.NewServer(db, *webDir)

	log.Printf("content calendar listening on http://localhost%s (data=%s)", *addr, *dataFile)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatal(err)
	}
}
