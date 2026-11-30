package main

import (
	"embed"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

//go:embed static/*
var staticFiles embed.FS

type Server struct {
	store   *FileStore
	planner MockPlanner
	static  http.Handler
	mux     *http.ServeMux
}

func NewServer(store *FileStore) *Server {
	server := &Server{
		store:   store,
		planner: MockPlanner{},
	}
	staticRoot, err := fs.Sub(staticFiles, "static")
	if err != nil {
		panic("加载静态资源: " + err.Error())
	}
	server.static = http.FileServer(http.FS(staticRoot))
	server.routes()
	return server
}

func (s *Server) routes() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", s.handleIndex)
	mux.Handle("GET /static/", http.StripPrefix("/static/", s.static))
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /api/tables", s.handleListTables)
	mux.HandleFunc("POST /api/tables", s.handleCreateTable)
	mux.HandleFunc("GET /api/tables/{id}", s.handleGetTable)
	mux.HandleFunc("GET /api/tables/{id}/export", s.handleExportTable)
	mux.HandleFunc("POST /api/tables/{id}/plan", s.handlePlan)
	mux.HandleFunc("POST /api/tables/{id}/apply", s.handleApply)
	mux.HandleFunc("POST /api/tables/{id}/undo", s.handleUndo)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	s.mux = mux
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "same-origin")
	if strings.HasPrefix(r.URL.Path, "/api/") {
		w.Header().Set("Cache-Control", "no-store")
	} else {
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; connect-src 'self'")
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	raw, err := staticFiles.ReadFile("static/index.html")
	if err != nil {
		http.Error(w, "页面加载失败", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(raw)
}

func (s *Server) handleListTables(w http.ResponseWriter, _ *http.Request) {
	tables, err := s.store.ListTables()
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tables": tables})
}

func (s *Server) handleGetTable(w http.ResponseWriter, r *http.Request) {
	table, err := s.store.GetTable(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"table": table})
}

type createTableRequest struct {
	Name string `json:"name"`
	CSV  string `json:"csv"`
}

func (s *Server) handleCreateTable(w http.ResponseWriter, r *http.Request) {
	contentType := r.Header.Get("Content-Type")
	if strings.HasPrefix(contentType, "multipart/form-data") {
		s.handleMultipartCreate(w, r)
		return
	}

	var request createTableRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	s.createTable(w, request.Name, request.CSV)
}

func (s *Server) handleMultipartCreate(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 6<<20)
	if err := r.ParseMultipartForm(6 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_upload", "无法读取上传文件")
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "missing_file", "请选择 CSV 文件")
		return
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 6<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_upload", "读取 CSV 文件失败")
		return
	}
	s.createTable(w, r.FormValue("name"), string(raw))
}

func (s *Server) createTable(w http.ResponseWriter, name, content string) {
	if len(content) > 5<<20 {
		writeError(w, http.StatusRequestEntityTooLarge, "file_too_large", "CSV 文件不能超过 5 MB")
		return
	}
	snapshot, err := ParseCSV(strings.NewReader(content))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_csv", err.Error())
		return
	}
	table, err := s.store.CreateTable(name, snapshot)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"table": table})
}

func (s *Server) handleExportTable(w http.ResponseWriter, r *http.Request) {
	table, err := s.store.GetTable(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	encodedName := url.PathEscape(table.Name + "-v" + strconv.Itoa(table.Version) + ".csv")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+encodedName)
	w.WriteHeader(http.StatusOK)
	writer := csv.NewWriter(w)
	_ = writer.Write(table.Columns)
	for _, row := range table.Rows {
		_ = writer.Write(row)
	}
	writer.Flush()
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 6<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return fmt.Errorf("请求 JSON 无效: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("请求只能包含一个 JSON 对象")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, ErrorResponse{Error: APIError{Code: code, Message: message}})
}

func writeStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errNotFound):
		writeError(w, http.StatusNotFound, "not_found", "资源不存在")
	case errors.Is(err, errConflict):
		writeError(w, http.StatusConflict, "version_conflict", err.Error())
	case errors.Is(err, errInvalid):
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器处理失败")
	}
}
