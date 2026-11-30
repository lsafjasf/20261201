// Package httpapi 用标准库 net/http 暴露 JSON API 与静态页面。
package httpapi

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"strings"

	"leadscore/internal/service"
	"leadscore/internal/store"
)

//go:embed static
var staticFS embed.FS

type Server struct {
	svc *service.Service
}

func New(svc *service.Service) *Server {
	return &Server{svc: svc}
}

// Handler 注册全部路由。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/leads", s.listLeads)
	mux.HandleFunc("POST /api/leads", s.createLead)
	mux.HandleFunc("GET /api/leads/{id}", s.getLead)
	mux.HandleFunc("PATCH /api/leads/{id}", s.updateLead)
	mux.HandleFunc("POST /api/leads/{id}/rescore", s.rescore)
	mux.HandleFunc("POST /api/leads/{id}/manual-score", s.manualScore)
	mux.HandleFunc("POST /api/leads/{id}/unfreeze", s.unfreeze)
	mux.HandleFunc("GET /api/duplicates", s.duplicates)
	mux.HandleFunc("POST /api/merges", s.merge)
	mux.HandleFunc("GET /api/merges", s.listMerges)
	mux.HandleFunc("POST /api/merges/{id}/undo", s.undoMerge)
	mux.HandleFunc("GET /api/config", s.getConfig)
	mux.HandleFunc("PUT /api/config", s.setConfig)

	sub, _ := fs.Sub(staticFS, "static")
	mux.Handle("GET /", http.FileServer(http.FS(sub)))
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func statusFor(err error) int {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, service.ErrFrozen),
		errors.Is(err, service.ErrMerged),
		errors.Is(err, service.ErrAlreadyUndone),
		errors.Is(err, service.ErrScoreRange):
		return http.StatusConflict
	default:
		if strings.Contains(err.Error(), "必须") ||
			strings.Contains(err.Error(), "至少") {
			return http.StatusBadRequest
		}
		return http.StatusInternalServerError
	}
}
