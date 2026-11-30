package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"sourced-report/internal/mock"
	"sourced-report/internal/report"
	"sourced-report/internal/store"
)

type Server struct {
	store *store.Store
}

func New(st *store.Store) *http.ServeMux {
	s := &Server{store: st}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/reports", s.listReports)
	mux.HandleFunc("POST /api/reports", s.createReport)
	mux.HandleFunc("GET /api/reports/{id}", s.getReport)
	mux.HandleFunc("PUT /api/reports/{id}", s.updateReport)
	mux.HandleFunc("DELETE /api/reports/{id}", s.deleteReport)
	mux.HandleFunc("GET /api/reports/{id}/export", s.exportReport)
	mux.HandleFunc("POST /api/reports/{id}/merge", s.mergeSources)
	mux.HandleFunc("POST /api/import", s.importMarkdown)
	mux.HandleFunc("POST /api/mock/rewrite", s.mockRewrite)
	return mux
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "model": mock.Name})
}

func (s *Server) listReports(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"reports": s.store.List()})
}

func (s *Server) createReport(w http.ResponseWriter, r *http.Request) {
	var input report.Report
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(input.Title) == "" {
		input.Title = "未命名来源报告"
	}
	created, err := s.store.Create(&input)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) getReport(w http.ResponseWriter, r *http.Request) {
	item, err := s.store.Get(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) updateReport(w http.ResponseWriter, r *http.Request) {
	var input report.Report
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	updated, err := s.store.Update(r.PathValue("id"), &input)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) deleteReport(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Delete(r.PathValue("id")); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) exportReport(w http.ResponseWriter, r *http.Request) {
	item, err := s.store.Get(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	markdown, err := report.ExportMarkdown(item)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.md"`, safeFilename(item.ID)))
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, markdown)
}

type mergeRequest struct {
	Keep    int   `json:"keep"`
	Numbers []int `json:"numbers"`
	Merge   []int `json:"merge"`
}

func (s *Server) mergeSources(w http.ResponseWriter, r *http.Request) {
	var input mergeRequest
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	selected := input.Numbers
	if len(selected) == 0 {
		selected = input.Merge
	}
	if len(selected) < 2 && input.Keep <= 0 {
		writeError(w, http.StatusBadRequest, errors.New("至少选择两条来源进行合并"))
		return
	}
	keep := input.Keep
	if keep <= 0 && len(selected) > 0 {
		keep = selected[0]
	}
	mergeWith := make([]int, 0, len(selected))
	for _, number := range selected {
		if number != keep {
			mergeWith = append(mergeWith, number)
		}
	}
	if len(mergeWith) == 0 {
		writeError(w, http.StatusBadRequest, errors.New("至少选择两条来源进行合并"))
		return
	}

	item, err := s.store.Get(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if err := report.MergeSources(item, keep, mergeWith); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	updated, err := s.store.Update(item.ID, item)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) importMarkdown(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	markdown := string(body)
	if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		var payload struct {
			Markdown string `json:"markdown"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		markdown = payload.Markdown
	}
	imported, err := report.ImportMarkdown(markdown)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	created, err := s.store.Create(imported)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) mockRewrite(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Text        string `json:"text"`
		Instruction string `json:"instruction"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(payload.Text) == "" {
		writeError(w, http.StatusBadRequest, errors.New("文本不能为空"))
		return
	}
	writeJSON(w, http.StatusOK, mock.Rewrite(payload.Text, payload.Instruction))
}

func decodeJSON(r *http.Request, dst any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 8<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return fmt.Errorf("请求 JSON 无效: %w", err)
	}
	return nil
}

func writeStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeError(w, http.StatusInternalServerError, err)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func safeFilename(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "report"
	}
	var out strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			out.WriteRune(r)
		}
	}
	if out.Len() == 0 {
		return "report"
	}
	return out.String()
}
