package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"notemerger/internal/domain"
	"notemerger/internal/model"
	"notemerger/internal/store"
)

type Server struct {
	store *store.Store
	mux   *http.ServeMux
}

func New(st *store.Store) *Server {
	s := &Server{store: st, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /health", s.health)
	s.mux.HandleFunc("GET /notes", s.listNotes)
	s.mux.HandleFunc("POST /notes", s.createNote)
	s.mux.HandleFunc("GET /merges", s.listMerges)
	s.mux.HandleFunc("POST /merges", s.createMerge)
	s.mux.HandleFunc("GET /merges/{id}", s.getMerge)

	s.mux.HandleFunc("POST /merges/{id}/paragraphs/{paragraphId}/accept", s.acceptParagraph)
	s.mux.HandleFunc("POST /merges/{id}/paragraphs/{paragraphId}/edit", s.editParagraph)
	s.mux.HandleFunc("POST /merges/{id}/paragraphs/{paragraphId}/delete", s.deleteParagraph)
	s.mux.HandleFunc("POST /merges/{id}/paragraphs/{paragraphId}/restore", s.restoreParagraph)
	s.mux.HandleFunc("POST /merges/{id}/paragraphs/{paragraphId}/move", s.moveParagraph)

	s.mux.HandleFunc("POST /merges/{id}/themes/{themeId}/rename", s.renameTheme)
	s.mux.HandleFunc("POST /merges/{id}/versions", s.saveVersion)
	s.mux.HandleFunc("POST /merges/{id}/finalize", s.finalize)
	s.mux.HandleFunc("POST /merges/{id}/reopen", s.reopen)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "model": model.Name})
}

func (s *Server) listNotes(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.ListNotes())
}

func (s *Server) createNote(w http.ResponseWriter, r *http.Request) {
	var in store.NewNoteInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if in.Title == "" || in.Content == "" {
		writeError(w, http.StatusBadRequest, "title 和 content 不能为空")
		return
	}
	note, err := s.store.CreateNote(in)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, note)
}

func (s *Server) listMerges(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.ListMerges())
}

func (s *Server) getMerge(w http.ResponseWriter, r *http.Request) {
	merge, err := s.store.GetMerge(r.PathValue("id"))
	if err != nil {
		writeNotFound(w, err)
		return
	}
	writeJSON(w, http.StatusOK, merge)
}

type createMergeRequest struct {
	NoteIDs []string `json:"noteIds"`
}

func (s *Server) createMerge(w http.ResponseWriter, r *http.Request) {
	var req createMergeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(req.NoteIDs) < 2 {
		writeError(w, http.StatusBadRequest, "请至少勾选两篇笔记")
		return
	}

	notes := make([]domain.Note, 0, len(req.NoteIDs))
	seen := map[string]bool{}
	for _, id := range req.NoteIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		note, err := s.store.GetNote(id)
		if err != nil {
			writeError(w, http.StatusBadRequest, "笔记不存在: "+id)
			return
		}
		notes = append(notes, note)
	}

	merge := model.Generate(notes)
	saved, err := s.store.CreateMerge(merge)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, saved)
}

func writeNotFound(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "资源不存在")
		return
	}
	writeError(w, http.StatusInternalServerError, err.Error())
}

func decodeJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
