package api

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"time"

	"churnlens/internal/store"
)

type Server struct {
	store  *store.Store
	static fs.FS
	mux    *http.ServeMux
}

func New(st *store.Store, static fs.FS) *Server {
	server := &Server{store: st, static: static, mux: http.NewServeMux()}
	server.routes()
	return server
}

func (s *Server) Handler() http.Handler {
	return s.securityHeaders(s.mux)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/meta", s.handleMeta)
	s.mux.HandleFunc("GET /api/users", s.handleUsers)
	s.mux.HandleFunc("GET /api/users/{id}", s.handleUserDetail)
	s.mux.HandleFunc("POST /api/users/{id}/reanalyze", s.handleReanalyze)
	s.mux.HandleFunc("POST /api/users/{id}/adjust", s.handleAdjust)
	s.mux.HandleFunc("GET /api/users/{id}/diff", s.handleDiff)
	s.mux.HandleFunc("GET /api/analytics", s.handleAnalytics)
	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "接口不存在")
	})
	s.mux.Handle("/", s.staticHandler())
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) staticHandler() http.Handler {
	fileServer := http.FileServer(http.FS(s.static))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeError(w, http.StatusMethodNotAllowed, "仅支持 GET 请求")
			return
		}
		if r.URL.Path == "/" {
			w.Header().Set("Cache-Control", "no-cache")
		}
		fileServer.ServeHTTP(w, r)
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "请求数据格式无效："+err.Error())
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("编码响应失败: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, store.ErrNoChange):
		writeError(w, http.StatusConflict, err.Error())
	default:
		log.Printf("处理请求失败: %v", err)
		writeError(w, http.StatusBadRequest, err.Error())
	}
}

type dateRange struct {
	From     string
	To       string
	HasFrom  bool
	HasTo    bool
	Location *time.Location
}

func parseDateRange(from, to string) (dateRange, error) {
	result := dateRange{From: from, To: to, Location: time.UTC}
	if from != "" {
		if _, err := time.Parse("2006-01-02", from); err != nil {
			return result, errors.New("开始日期格式应为 YYYY-MM-DD")
		}
		result.HasFrom = true
	}
	if to != "" {
		if _, err := time.Parse("2006-01-02", to); err != nil {
			return result, errors.New("结束日期格式应为 YYYY-MM-DD")
		}
		result.HasTo = true
	}
	if result.HasFrom && result.HasTo && result.From > result.To {
		return result, errors.New("开始日期不能晚于结束日期")
	}
	return result, nil
}

func (r dateRange) includes(date string) bool {
	if r.HasFrom && date < r.From {
		return false
	}
	if r.HasTo && date > r.To {
		return false
	}
	return true
}
