package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

var store *Store

func main() {
	var err error
	store, err = OpenStore("data")
	if err != nil {
		log.Fatalf("open store: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/documents", handleList)
	mux.HandleFunc("POST /api/documents", handleCreate)
	mux.HandleFunc("GET /api/documents/{id}", handleGet)
	mux.HandleFunc("DELETE /api/documents/{id}", handleDelete)
	mux.HandleFunc("PUT /api/documents/{id}/segments/{segID}", handleUpdateSegment)
	mux.HandleFunc("PUT /api/documents/{id}/glossary", handleUpdateGlossary)
	mux.HandleFunc("POST /api/documents/{id}/reapply", handleReapply)
	mux.Handle("/", http.FileServer(http.Dir("static")))

	addr := ":" + getenv("PORT", "8080")
	log.Printf("doc translate proofreading server on http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func newID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// processDocument runs the local mock model over a document: segment,
// translate, extract glossary, and flag positions needing confirmation.
func processDocument(doc *Document) {
	doc.Direction = detectDirection(doc.Source)
	doc.Segments = segmentMarkdown(doc.Source)
	doc.Glossary = extractGlossary(doc.Source, doc.Direction)
	for i := range doc.Segments {
		seg := &doc.Segments[i]
		if seg.Type == "code" {
			seg.Translation = seg.Source
			seg.Status = "translated"
			continue
		}
		tr, uncovered := translateText(seg.Source, doc.Direction, doc.Glossary)
		seg.Translation = tr
		if reason := pendingReason(seg.Source, doc.Direction, uncovered, doc.Glossary); reason != "" {
			seg.Status = "pending"
			seg.Note = reason
		} else {
			seg.Status = "translated"
		}
	}
}

type createRequest struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

func handleList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, store.List())
}

func handleCreate(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	req.Content = strings.TrimSpace(req.Content)
	if req.Content == "" {
		writeErr(w, http.StatusBadRequest, "content is empty")
		return
	}
	if req.Title == "" {
		req.Title = "未命名文档"
	}
	doc := &Document{
		ID:        newID(),
		Title:     req.Title,
		Source:    req.Content,
		CreatedAt: time.Now(),
	}
	processDocument(doc)
	if err := store.Put(doc); err != nil {
		writeErr(w, http.StatusInternalServerError, "save failed")
		return
	}
	writeJSON(w, http.StatusCreated, doc)
}

func handleGet(w http.ResponseWriter, r *http.Request) {
	doc, ok := store.Get(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "document not found")
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func handleDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, ok := store.Get(id); !ok {
		writeErr(w, http.StatusNotFound, "document not found")
		return
	}
	if err := store.Delete(id); err != nil {
		writeErr(w, http.StatusInternalServerError, "delete failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type segmentUpdate struct {
	Translation string `json:"translation"`
	Confirm     bool   `json:"confirm"`
}

func handleUpdateSegment(w http.ResponseWriter, r *http.Request) {
	doc, ok := store.Get(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "document not found")
		return
	}
	var req segmentUpdate
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	segID := r.PathValue("segID")
	for i := range doc.Segments {
		seg := &doc.Segments[i]
		if seg.ID != segID {
			continue
		}
		if req.Confirm {
			seg.Status = "confirmed"
			seg.Note = ""
		}
		if req.Translation != "" && req.Translation != seg.Translation {
			seg.Translation = req.Translation
			seg.Edited = true
			seg.Status = "edited"
			seg.Note = ""
		}
		if err := store.Put(doc); err != nil {
			writeErr(w, http.StatusInternalServerError, "save failed")
			return
		}
		writeJSON(w, http.StatusOK, seg)
		return
	}
	writeErr(w, http.StatusNotFound, "segment not found")
}

type glossaryUpdate struct {
	Terms []Term `json:"terms"`
}

func handleUpdateGlossary(w http.ResponseWriter, r *http.Request) {
	doc, ok := store.Get(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "document not found")
		return
	}
	var req glossaryUpdate
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	clean := make([]Term, 0, len(req.Terms))
	for _, t := range req.Terms {
		t.Source = strings.TrimSpace(t.Source)
		t.Target = strings.TrimSpace(t.Target)
		if t.Source != "" && t.Target != "" {
			t.Locked = true
			clean = append(clean, t)
		}
	}
	doc.Glossary = clean
	if err := store.Put(doc); err != nil {
		writeErr(w, http.StatusInternalServerError, "save failed")
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

// handleReapply re-runs the mock model with the current glossary. Segments
// the user already edited or confirmed keep their human text.
func handleReapply(w http.ResponseWriter, r *http.Request) {
	doc, ok := store.Get(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "document not found")
		return
	}
	for i := range doc.Segments {
		seg := &doc.Segments[i]
		if seg.Type == "code" || seg.Edited || seg.Status == "confirmed" {
			continue
		}
		tr, uncovered := translateText(seg.Source, doc.Direction, doc.Glossary)
		seg.Translation = tr
		if reason := pendingReason(seg.Source, doc.Direction, uncovered, doc.Glossary); reason != "" {
			seg.Status = "pending"
			seg.Note = reason
		} else {
			seg.Status = "translated"
			seg.Note = ""
		}
	}
	if err := store.Put(doc); err != nil {
		writeErr(w, http.StatusInternalServerError, "save failed")
		return
	}
	writeJSON(w, http.StatusOK, doc)
}
