package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	dir := os.Getenv("DATA_DIR")
	if dir == "" {
		dir = "data"
	}
	store, err := OpenStore(dir)
	if err != nil {
		log.Fatal(err)
	}
	if len(store.RuleSets) == 0 {
		seed(store)
	}
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	log.Printf("listening on %s, data dir %s", addr, dir)
	log.Fatal(http.ListenAndServe(addr, newServer(store).mux))
}
