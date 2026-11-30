package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

type Message struct {
	ID     string `json:"id"`
	Sender string `json:"sender"` // "customer" or "agent"
	Text   string `json:"text"`
	Time   string `json:"time"`
}

type Conversation struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Customer string    `json:"customer"`
	Messages []Message `json:"messages"`
}

type SummaryItem struct {
	ID      string   `json:"id"`
	Text    string   `json:"text"`
	Sources []string `json:"sources"` // message IDs
}

type Summary struct {
	ConversationID string        `json:"conversationId"`
	Requests       []SummaryItem `json:"requests"`  // 客户诉求
	Confirmed      []SummaryItem `json:"confirmed"` // 已确认信息
	Pending        []SummaryItem `json:"pending"`   // 待解决问题
	UpdatedAt      string        `json:"updatedAt"`
}

type store struct {
	mu            sync.Mutex
	dir           string
	conversations []Conversation
	summaries     map[string]Summary
}

func loadJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

func newStore(dir string) (*store, error) {
	s := &store{dir: dir, summaries: map[string]Summary{}}
	if err := loadJSON(filepath.Join(dir, "conversations.json"), &s.conversations); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "summaries.json")
	if err := loadJSON(path, &s.summaries); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		s.summaries = map[string]Summary{}
	}
	return s, nil
}

func (s *store) saveSummariesLocked() error {
	data, err := json.MarshalIndent(s.summaries, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, "summaries.json.tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, "summaries.json"))
}

func (s *store) findConversation(id string) (Conversation, bool) {
	for _, c := range s.conversations {
		if c.ID == id {
			return c, true
		}
	}
	return Conversation{}, false
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

type convListItem struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	Customer      string `json:"customer"`
	MessageCount  int    `json:"messageCount"`
	HasSummary    bool   `json:"hasSummary"`
	LastMessageAt string `json:"lastMessageAt"`
}

func (s *store) handleListConversations(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := make([]convListItem, 0, len(s.conversations))
	for _, c := range s.conversations {
		last := ""
		if n := len(c.Messages); n > 0 {
			last = c.Messages[n-1].Time
		}
		_, has := s.summaries[c.ID]
		items = append(items, convListItem{
			ID: c.ID, Title: c.Title, Customer: c.Customer,
			MessageCount: len(c.Messages), HasSummary: has, LastMessageAt: last,
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	writeJSON(w, http.StatusOK, items)
}

func (s *store) handleGetConversation(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.findConversation(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "conversation not found")
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *store) handleGetSummary(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sum, ok := s.summaries[r.PathValue("id")]
	if !ok {
		writeErr(w, http.StatusNotFound, "summary not found")
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

func (s *store) handleGenerateSummary(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := r.PathValue("id")
	c, ok := s.findConversation(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "conversation not found")
		return
	}
	sum := Summarize(c)
	sum.UpdatedAt = time.Now().Format(time.RFC3339)
	s.summaries[id] = sum
	if err := s.saveSummariesLocked(); err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to save summary")
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

func (s *store) handleUpdateSummary(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var sum Summary
	if err := json.NewDecoder(r.Body).Decode(&sum); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if sum.ConversationID != "" && sum.ConversationID != id {
		writeErr(w, http.StatusBadRequest, "conversationId mismatch")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.findConversation(id); !ok {
		writeErr(w, http.StatusNotFound, "conversation not found")
		return
	}
	sum.ConversationID = id
	sum.UpdatedAt = time.Now().Format(time.RFC3339)
	s.summaries[id] = sum
	if err := s.saveSummariesLocked(); err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to save summary")
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

func main() {
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = "data"
	}
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	s, err := newStore(dataDir)
	if err != nil {
		log.Fatalf("load data: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/conversations", s.handleListConversations)
	mux.HandleFunc("GET /api/conversations/{id}", s.handleGetConversation)
	mux.HandleFunc("GET /api/conversations/{id}/summary", s.handleGetSummary)
	mux.HandleFunc("POST /api/conversations/{id}/summary", s.handleGenerateSummary)
	mux.HandleFunc("PUT /api/conversations/{id}/summary", s.handleUpdateSummary)
	mux.Handle("GET /", http.FileServer(http.Dir("static")))

	log.Printf("listening on %s (data dir: %s)", addr, dataDir)
	log.Fatal(http.ListenAndServe(addr, mux))
}
