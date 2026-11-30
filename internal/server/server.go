// Package server 用 net/http 标准库暴露 REST API 与静态页面。
package server

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"strings"

	"resumereview/internal/model"
	"resumereview/internal/service"
	"resumereview/internal/store"
)

//go:embed web/*
var webFS embed.FS

type Server struct {
	svc *service.Service
	st  *store.Store
	mux *http.ServeMux
}

func New(svc *service.Service, st *store.Store) (*Server, error) {
	s := &Server{svc: svc, st: st, mux: http.NewServeMux()}
	s.routes()
	static, err := fs.Sub(webFS, "web")
	if err != nil {
		return nil, err
	}
	s.mux.Handle("GET /", http.FileServer(http.FS(static)))
	return s, nil
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/candidates", s.listCandidates)
	s.mux.HandleFunc("POST /api/candidates", s.createCandidate)
	s.mux.HandleFunc("GET /api/candidates/{id}", s.getCandidate)
	s.mux.HandleFunc("POST /api/candidates/{id}/versions", s.uploadVersion)
	s.mux.HandleFunc("POST /api/candidates/{id}/decisions", s.decide)
	s.mux.HandleFunc("POST /api/candidates/{id}/rollback", s.rollback)
}

func (s *Server) listCandidates(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]model.CandidateSummary, 0, len(list))
	for _, c := range list {
		open := 0
		for _, conf := range c.Conflicts {
			if !conf.Resolved {
				open++
			}
		}
		updated := c.CreatedAt
		if n := len(c.Audit); n > 0 {
			updated = c.Audit[n-1].At
		}
		out = append(out, model.CandidateSummary{
			ID: c.ID, Name: c.Name, VersionCount: len(c.Versions),
			OpenConflict: open, UpdatedAt: updated,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

type createReq struct {
	RawContent string `json:"raw_content"`
	Source     string `json:"source"`
}

func decode(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func (s *Server) createCandidate(w http.ResponseWriter, r *http.Request) {
	var req createReq
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体无效: "+err.Error())
		return
	}
	if strings.TrimSpace(req.Source) == "" {
		req.Source = "manual-upload"
	}
	c, err := s.svc.Create(req.RawContent, req.Source)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) getCandidate(w http.ResponseWriter, r *http.Request) {
	c, err := s.st.Get(r.PathValue("id"))
	if err != nil {
		s.handleLoadError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) uploadVersion(w http.ResponseWriter, r *http.Request) {
	var req createReq
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体无效: "+err.Error())
		return
	}
	if strings.TrimSpace(req.Source) == "" {
		req.Source = "manual-upload"
	}
	c, err := s.svc.UploadVersion(r.PathValue("id"), req.RawContent, req.Source)
	if err != nil {
		s.handleLoadError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) decide(w http.ResponseWriter, r *http.Request) {
	var req service.DecideRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体无效: "+err.Error())
		return
	}
	c, err := s.svc.Decide(r.PathValue("id"), req)
	if err != nil {
		var de *service.DecisionError
		if errors.As(err, &de) {
			writeJSON(w, http.StatusConflict, map[string]any{
				"error":    de.Error(),
				"conflict": de.Conflict,
			})
			return
		}
		s.handleLoadError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

type rollbackReq struct {
	Field    string `json:"field"`
	EventID  string `json:"event_id"`
	Reviewer string `json:"reviewer"`
}

func (s *Server) rollback(w http.ResponseWriter, r *http.Request) {
	var req rollbackReq
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体无效: "+err.Error())
		return
	}
	c, err := s.svc.Rollback(r.PathValue("id"), req.Field, req.EventID, req.Reviewer)
	if err != nil {
		s.handleLoadError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleLoadError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeError(w, http.StatusBadRequest, err.Error())
}
