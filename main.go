package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"
)

type server struct {
	store *Store
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

func (s *server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/documents", s.listDocuments)
	mux.HandleFunc("POST /api/documents", s.createDocument)
	mux.HandleFunc("GET /api/documents/{id}", s.getDocument)
	mux.HandleFunc("PUT /api/documents/{id}", s.updateDocument)
	mux.HandleFunc("DELETE /api/documents/{id}", s.deleteDocument)
	mux.HandleFunc("GET /api/documents/{id}/variants", s.listVariants)
	mux.HandleFunc("POST /api/documents/{id}/generate", s.generateVariants)
	mux.HandleFunc("GET /api/variants/{id}", s.getVariant)
	mux.HandleFunc("PUT /api/variants/{id}", s.updateVariant)
	mux.HandleFunc("DELETE /api/variants/{id}", s.deleteVariant)
	mux.HandleFunc("GET /api/variants/{id}/versions", s.listVersions)
	mux.HandleFunc("POST /api/variants/{id}/rollback", s.rollbackVariant)
	mux.Handle("/", http.FileServer(http.Dir("static")))
	return mux
}

// persist saves the store and reports failure as HTTP 500.
func (s *server) persist(w http.ResponseWriter) bool {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	if err := s.store.saveLocked(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return false
	}
	return true
}

func (s *server) listDocuments(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.ListDocuments())
}

func (s *server) createDocument(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title   string `json:"title"`
		Content string `json:"content"`
	}
	if !decode(w, r, &req) {
		return
	}
	d := s.store.CreateDocument(req.Title, req.Content)
	if !s.persist(w) {
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

func (s *server) getDocument(w http.ResponseWriter, r *http.Request) {
	d, ok := s.store.GetDocument(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "document not found")
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *server) updateDocument(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title   string `json:"title"`
		Content string `json:"content"`
	}
	if !decode(w, r, &req) {
		return
	}
	d, ok := s.store.UpdateDocument(r.PathValue("id"), req.Title, req.Content)
	if !ok {
		writeErr(w, http.StatusNotFound, "document not found")
		return
	}
	if !s.persist(w) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"document": d,
		"variants": s.store.ListVariants(d.ID),
	})
}

func (s *server) deleteDocument(w http.ResponseWriter, r *http.Request) {
	if !s.store.DeleteDocument(r.PathValue("id")) {
		writeErr(w, http.StatusNotFound, "document not found")
		return
	}
	if !s.persist(w) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) listVariants(w http.ResponseWriter, r *http.Request) {
	docID := r.PathValue("id")
	if _, ok := s.store.GetDocument(docID); !ok {
		writeErr(w, http.StatusNotFound, "document not found")
		return
	}
	vars := s.store.ListVariants(docID)
	type item struct {
		*Variant
		Content string `json:"content"`
	}
	out := []item{}
	for _, v := range vars {
		_, ver, _ := s.store.VariantContent(v.ID)
		content := ""
		if ver != nil {
			content = ver.Content
		}
		out = append(out, item{v, content})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) generateVariants(w http.ResponseWriter, r *http.Request) {
	vars, ok := s.store.GenerateVariants(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "document not found")
		return
	}
	if !s.persist(w) {
		return
	}
	writeJSON(w, http.StatusOK, vars)
}

func (s *server) getVariant(w http.ResponseWriter, r *http.Request) {
	v, ver, ok := s.store.VariantContent(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "variant not found")
		return
	}
	content := ""
	if ver != nil {
		content = ver.Content
	}
	writeJSON(w, http.StatusOK, map[string]any{"variant": v, "content": content})
}

func (s *server) updateVariant(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Content string `json:"content"`
	}
	if !decode(w, r, &req) {
		return
	}
	v, ok := s.store.UpdateVariant(r.PathValue("id"), req.Content)
	if !ok {
		writeErr(w, http.StatusNotFound, "variant not found")
		return
	}
	if !s.persist(w) {
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *server) deleteVariant(w http.ResponseWriter, r *http.Request) {
	if !s.store.DeleteVariant(r.PathValue("id")) {
		writeErr(w, http.StatusNotFound, "variant not found")
		return
	}
	if !s.persist(w) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) listVersions(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.store.GetVariant(r.PathValue("id")); !ok {
		writeErr(w, http.StatusNotFound, "variant not found")
		return
	}
	writeJSON(w, http.StatusOK, s.store.ListVersions(r.PathValue("id")))
}

func (s *server) rollbackVariant(w http.ResponseWriter, r *http.Request) {
	var req struct {
		VersionID string `json:"versionId"`
	}
	if !decode(w, r, &req) {
		return
	}
	v, ver, ok := s.store.RollbackVariant(r.PathValue("id"), req.VersionID)
	if !ok {
		writeErr(w, http.StatusNotFound, "variant or version not found")
		return
	}
	if !s.persist(w) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"variant": v, "version": ver})
}

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	flag.Parse()
	store, err := NewStore("data")
	if err != nil {
		log.Fatal(err)
	}
	s := &server{store: store}
	log.Printf("listening on http://localhost%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, s.routes()))
}
