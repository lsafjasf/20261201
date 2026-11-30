package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"
)

type server struct {
	store *Store
	rec   *Recommender
}

func main() {
	store, err := OpenStore("data")
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	if err := store.SeedDocs(seedDocs(time.Now())); err != nil {
		log.Fatalf("seed docs: %v", err)
	}
	srv := &server{store: store, rec: NewRecommender(NewMockModel())}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/recommendations", srv.handleRecommendations)
	mux.HandleFunc("POST /api/feedback", srv.handleFeedback)
	mux.HandleFunc("POST /api/read", srv.handleRead)
	mux.HandleFunc("GET /api/reads", srv.handleReads)
	mux.Handle("GET /", http.FileServer(http.Dir("static")))
	addr := ":" + getenv("PORT", "8080")
	log.Printf("listening on http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func (s *server) handleRecommendations(w http.ResponseWriter, r *http.Request) {
	limit := 8
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 50 {
			limit = n
		}
	}
	docs, reads, feedback := s.store.Snapshot()
	writeJSON(w, s.rec.Recommend(docs, reads, feedback, limit))
}

type feedbackRequest struct {
	ID     string `json:"id"`
	Action string `json:"action"` // pin | unpin | ignore | irrelevant | reset
}

func (s *server) handleFeedback(w http.ResponseWriter, r *http.Request) {
	var req feedbackRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if s.store.docByID(req.ID) == nil {
		writeError(w, http.StatusNotFound, "unknown document id")
		return
	}
	mutate := map[string]func(*Feedback){
		"pin":        func(f *Feedback) { f.Pinned = true },
		"unpin":      func(f *Feedback) { f.Pinned = false },
		"ignore":     func(f *Feedback) { f.Ignored = true },
		"irrelevant": func(f *Feedback) { f.Irrelevant = true },
		"reset":      func(f *Feedback) { *f = Feedback{} },
	}[req.Action]
	if mutate == nil {
		writeError(w, http.StatusBadRequest, "unknown action")
		return
	}
	if err := s.store.SetFeedback(req.ID, mutate); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *server) handleRead(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if s.store.docByID(req.ID) == nil {
		writeError(w, http.StatusNotFound, "unknown document id")
		return
	}
	if err := s.store.MarkRead(req.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

// handleReads 返回已读历史，便于前端展示。
func (s *server) handleReads(w http.ResponseWriter, r *http.Request) {
	_, reads, _ := s.store.Snapshot()
	docs := make([]Document, 0, len(reads))
	for _, id := range reads {
		if d := s.store.docByID(id); d != nil {
			docs = append(docs, *d)
		}
	}
	writeJSON(w, docs)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if v == nil {
		v = []any{}
	}
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write json: %v", err)
	}
}

func writeError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
