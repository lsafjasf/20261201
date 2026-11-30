package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"callnotes/internal/domain"
	"callnotes/internal/mockmodel"
	"callnotes/internal/store"
)

type Server struct {
	store  *store.Store
	static http.Handler
}

func New(data *store.Store, static http.Handler) *Server {
	return &Server{store: data, static: static}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/calls", s.listCalls)
	mux.HandleFunc("POST /api/calls", s.createCall)
	mux.HandleFunc("GET /api/calls/{id}", s.getCall)
	mux.HandleFunc("PATCH /api/calls/{id}/fields/{key}", s.updateField)
	mux.HandleFunc("PUT /api/calls/{id}/fields/{key}/lock", s.setLock)
	mux.HandleFunc("POST /api/calls/{id}/versions", s.addVersion)
	mux.HandleFunc("GET /api/search", s.search)
	mux.Handle("/", s.static)
	return requestLogger(mux)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "model": "local-mock", "time": domain.Now(),
	})
}

func (s *Server) listCalls(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"calls": s.store.List()})
}

func (s *Server) getCall(w http.ResponseWriter, r *http.Request) {
	call, err := s.store.Get(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, call)
}

type createCallRequest struct {
	Title    string `json:"title"`
	Customer string `json:"customer"`
	Company  string `json:"company"`
	Owner    string `json:"owner"`
	Filename string `json:"filename"`
	Text     string `json:"text"`
}

func (s *Server) createCall(w http.ResponseWriter, r *http.Request) {
	var request createCallRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	request.Customer = strings.TrimSpace(request.Customer)
	if request.Customer == "" {
		writeError(w, http.StatusBadRequest, "请填写客户姓名")
		return
	}
	segments, err := mockmodel.ParseTranscript(request.Filename, request.Text)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	now := domain.Now()
	filename := strings.TrimSpace(request.Filename)
	if filename == "" {
		filename = "通话转写-v1.txt"
	}
	call := domain.Call{
		ID:             fmt.Sprintf("call-%d", time.Now().UnixNano()),
		Title:          defaultText(strings.TrimSpace(request.Title), request.Customer+"的通话"),
		Customer:       request.Customer,
		Company:        defaultText(strings.TrimSpace(request.Company), "未填写公司"),
		Owner:          defaultText(strings.TrimSpace(request.Owner), "陈昊"),
		CreatedAt:      now,
		UpdatedAt:      now,
		CurrentVersion: 1,
		Fields:         mockmodel.Extract(segments, 1),
		Versions: []domain.TranscriptVersion{{
			Number: 1, Filename: filename, UploadedAt: now, Segments: segments,
		}},
		Audit: []domain.AuditEntry{{
			ID: 1, At: now, Type: "extract",
			Message: fmt.Sprintf("本地模型完成首次提取，识别 %d 个字段", recognizedCount(mockmodel.Extract(segments, 1))),
			Version: 1,
		}},
	}
	created, err := s.store.Create(call)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	callID := r.URL.Query().Get("callId")
	writeJSON(w, http.StatusOK, map[string]any{
		"query": query, "hits": s.store.Search(query, callID),
	})
}

func decodeJSON(r *http.Request, target any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(r.Body, 2<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("请求格式不正确: %w", err)
	}
	return nil
}

func writeStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "通话不存在")
		return
	}
	writeError(w, http.StatusInternalServerError, err.Error())
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write json: %v", err)
	}
}

func defaultText(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func recognizedCount(fields []domain.Field) int {
	count := 0
	for _, field := range fields {
		if strings.TrimSpace(field.Value) != "" {
			count++
		}
	}
	return count
}

func requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
		}
	})
}

func runeLen(value string) int {
	return utf8.RuneCountInString(value)
}

