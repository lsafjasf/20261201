package main

import (
	"flag"
	"log"
	"net/http"

	"learningpath/internal/httpapi"
	"learningpath/internal/service"
	"learningpath/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	dataPath := flag.String("data", "data/db.json", "JSON data file")
	seed := flag.Bool("seed", false, "reset data file to the built-in seed")
	flag.Parse()

	if *seed {
		if err := resetSeed(*dataPath); err != nil {
			log.Fatalf("seed: %v", err)
		}
		log.Printf("seed data written to %s", *dataPath)
	}

	st, err := store.Open(*dataPath)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	svc := service.New(st)
	server := &http.Server{
		Addr:    *addr,
		Handler: httpapi.New(svc, st).Handler(),
	}
	log.Printf("learning path server listening on %s", *addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
