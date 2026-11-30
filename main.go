package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"strconv"
)

var store *Store

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		log.Printf("encode: %v", err)
	}
}

func handleSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	writeJSON(w, store.Search(q.Get("q"), q.Get("person"), q.Get("topic")))
}

func handleContext(w http.ResponseWriter, r *http.Request) {
	segID := r.URL.Query().Get("segment")
	window, _ := strconv.Atoi(r.URL.Query().Get("window"))
	if window <= 0 || window > 10 {
		window = 3
	}
	segs := store.Context(segID, window)
	if segs == nil {
		http.Error(w, `{"error":"segment not found"}`, http.StatusNotFound)
		return
	}
	writeJSON(w, map[string]any{"segments": segs})
}

func handleRelations(w http.ResponseWriter, r *http.Request) {
	topic := r.URL.Query().Get("topic")
	var out []Relation
	for _, rel := range store.relations {
		if topic == "" || rel.Topic == topic {
			out = append(out, rel)
		}
	}
	writeJSON(w, map[string]any{"relations": out})
}

func handleCluster(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	c := store.clusterByID[id]
	if c == nil {
		http.Error(w, `{"error":"cluster not found"}`, http.StatusNotFound)
		return
	}
	writeJSON(w, c)
}

func handleMeta(w http.ResponseWriter, r *http.Request) {
	type person struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Role string `json:"role"`
	}
	peopleSeen := map[string]bool{}
	var people []person
	topicSeen := map[string]bool{}
	var topics []string
	for _, iv := range store.interviews {
		if !peopleSeen[iv.Interviewee.ID] {
			peopleSeen[iv.Interviewee.ID] = true
			people = append(people, person{iv.Interviewee.ID, iv.Interviewee.Name, iv.Interviewee.Role})
		}
	}
	for _, c := range store.clusters {
		for _, t := range c.Topics {
			if !topicSeen[t] {
				topicSeen[t] = true
				topics = append(topics, t)
			}
		}
	}
	writeJSON(w, map[string]any{
		"people": people, "topics": topics,
		"interviews": len(store.interviews), "clusters": len(store.clusters),
	})
}

func main() {
	dataDir := flag.String("data", "data", "directory with interview JSON files")
	addr := flag.String("addr", ":8080", "listen address")
	staticDir := flag.String("static", "static", "static assets directory")
	flag.Parse()

	var err error
	store, err = LoadStore(*dataDir)
	if err != nil {
		log.Fatalf("load store: %v", err)
	}
	log.Printf("loaded %d interviews, %d viewpoint clusters, %d relations",
		len(store.interviews), len(store.clusters), len(store.relations))

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/search", handleSearch)
	mux.HandleFunc("GET /api/meta", handleMeta)
	mux.HandleFunc("GET /api/context", handleContext)
	mux.HandleFunc("GET /api/relations", handleRelations)
	mux.HandleFunc("GET /api/cluster", handleCluster)
	mux.Handle("/", http.FileServer(http.Dir(*staticDir)))

	log.Printf("listening on %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}
