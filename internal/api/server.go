package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"content-calendar/internal/schedule"
	"content-calendar/internal/store"
)

// Server wires the store and scheduling engine to HTTP handlers.
type Server struct {
	db     *store.DB
	engine *schedule.Engine
	mux    *http.ServeMux
}

func NewServer(db *store.DB, webDir string) http.Handler {
	s := &Server{db: db, engine: schedule.New(), mux: http.NewServeMux()}
	s.routes(webDir)
	return logRequests(s.mux)
}

func (s *Server) routes(webDir string) {
	s.mux.HandleFunc("GET /api/tasks", s.listTasks)
	s.mux.HandleFunc("POST /api/tasks", s.createTask)
	s.mux.HandleFunc("GET /api/tasks/{id}", s.getTask)
	s.mux.HandleFunc("PUT /api/tasks/{id}", s.updateTask)
	s.mux.HandleFunc("DELETE /api/tasks/{id}", s.deleteTask)
	s.mux.HandleFunc("POST /api/tasks/{id}/lock", s.setLock)
	s.mux.HandleFunc("POST /api/tasks/apply-dates", s.applyDates)

	s.mux.HandleFunc("POST /api/schedule/preview", s.preview)
	s.mux.HandleFunc("POST /api/schedule/apply", s.applyReschedule)
	s.mux.HandleFunc("GET /api/schedule/scan", s.scan)

	s.mux.HandleFunc("GET /api/dependencies", s.listDeps)
	s.mux.HandleFunc("GET /api/meta", s.meta)

	if webDir != "" {
		s.mux.Handle("GET /", http.FileServer(http.Dir(webDir)))
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write json: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return false
	}
	return true
}

func mapStoreError(err error) int {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, store.ErrDuplicateID), errors.Is(err, store.ErrSelfDep),
		errors.Is(err, store.ErrUnknownDep), errors.Is(err, store.ErrCycle):
		return http.StatusUnprocessableEntity
	default:
		return http.StatusBadRequest
	}
}

func logRequests(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			log.Printf("%s %s", r.Method, r.URL.RequestURI())
		}
		h.ServeHTTP(w, r)
	})
}
