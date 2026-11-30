package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

type Server struct {
	store   *Store
	webDir  string
	now     func() time.Time
	started time.Time
}

func NewServer(store *Store, webDir string) *Server {
	return &Server{store: store, webDir: webDir, now: time.Now, started: time.Now()}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", s.handleHealth)
	mux.HandleFunc("/api/bootstrap", s.handleBootstrap)
	mux.HandleFunc("/api/report", s.handleReport)
	mux.HandleFunc("/api/evidence", s.handleEvidence)
	mux.HandleFunc("/api/history", s.handleHistory)
	mux.HandleFunc("/api/snapshots", s.handleSnapshots)
	mux.HandleFunc("/api/export", s.handleExport)
	mux.HandleFunc("/api/mock/classify", s.handleMockClassify)
	mux.HandleFunc("/api/topics/", s.handleTopicAction)
	mux.HandleFunc("/api/snapshots/", s.handleSnapshot)
	mux.HandleFunc("/", s.handleStatic)
	return s.withHeaders(mux)
}

func (s *Server) withHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Cache-Control", "no-store")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	topics, evidence, snapshots := s.store.Stats()
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok", "uptime_seconds": int(time.Since(s.started).Seconds()),
		"topics": topics, "evidence": evidence, "snapshots": snapshots,
	})
}

func (s *Server) handleBootstrap(w http.ResponseWriter, _ *http.Request) {
	topics, evidence, snapshots := s.store.Stats()
	writeJSON(w, http.StatusOK, map[string]any{
		"app": map[string]string{
			"name": "回声 · 知识缺口雷达", "subtitle": "让每一个重复问题只被看见一次",
		},
		"tenants": tenantDefs, "departments": departmentDefs,
		"channels": channelDefs, "roles": roleDefs, "periods": periodDefs,
		"model": s.store.model.Info(),
		"stats": map[string]int{
			"topics": topics, "evidence": evidence, "snapshots": snapshots,
		},
		"now": s.now().Format(time.RFC3339),
	})
}

func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	period := fallback(r.URL.Query().Get("period"), "week")
	role := fallback(r.URL.Query().Get("role"), "all")
	report, err := s.store.Report(period, role, s.now())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleEvidence(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	var input EvidenceInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式无效："+err.Error())
		return
	}
	if input.Actor == "" {
		input.Actor = "知识运营"
	}
	now := s.now()
	result, err := s.store.Ingest(input, now)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	role := fallback(r.URL.Query().Get("role"), "all")
	writeJSON(w, http.StatusOK, map[string]any{
		"role": roleByKey(role), "snapshots": s.store.History(role),
	})
}

type snapshotRequest struct {
	Period string `json:"period"`
	Role   string `json:"role"`
}

func (s *Server) handleSnapshots(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	var input snapshotRequest
	_ = decodeJSON(r, &input)
	snapshot, err := s.store.Archive(fallback(input.Period, "week"), fallback(input.Role, "all"), s.now())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, snapshot)
}

func (s *Server) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/snapshots/")
	snapshot, err := s.store.Snapshot(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}

func (s *Server) handleMockClassify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	var input struct {
		Question string `json:"question"`
	}
	if err := decodeJSON(r, &input); err != nil || strings.TrimSpace(input.Question) == "" {
		writeError(w, http.StatusBadRequest, "请提供 question")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"model": s.store.model.Info(), "classification": s.store.model.Classify(input.Question),
	})
}

func (s *Server) handleTopicAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/topics/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) != 2 {
		writeError(w, http.StatusNotFound, "接口不存在")
		return
	}
	topicID, action := parts[0], parts[1]
	var input struct {
		Actor  string `json:"actor"`
		Reason string `json:"reason"`
	}
	_ = decodeJSON(r, &input)
	now := s.now()
	var topic Topic
	var err error
	switch action {
	case "ignore":
		topic, err = s.store.IgnoreTopic(topicID, input.Actor, input.Reason, now)
	case "reopen":
		topic, err = s.store.ReopenTopic(topicID, input.Actor, now)
	default:
		writeError(w, http.StatusNotFound, "接口不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"topic": topic})
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	name := "index.html"
	if strings.HasPrefix(r.URL.Path, "/static/") {
		name = strings.TrimPrefix(r.URL.Path, "/static/")
	} else if r.URL.Path == "/app.js" || r.URL.Path == "/styles.css" || r.URL.Path == "/favicon.svg" {
		name = strings.TrimPrefix(r.URL.Path, "/")
	} else if r.URL.Path != "/" {
		writeError(w, http.StatusNotFound, "页面不存在")
		return
	}
	if strings.Contains(name, "..") || filepath.IsAbs(name) {
		writeError(w, http.StatusBadRequest, "非法路径")
		return
	}
	http.ServeFile(w, r, filepath.Join(s.webDir, filepath.FromSlash(name)))
}

func decodeJSON(r *http.Request, target any) error {
	defer r.Body.Close()
	limited := io.LimitReader(r.Body, 1<<20)
	decoder := json.NewDecoder(limited)
	if err := decoder.Decode(target); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	writeJSON(w, status, map[string]string{"error": message})
}

func mustAbs(path string) string {
	absolute, err := filepath.Abs(path)
	if err != nil {
		fmt.Println("resolve path:", err)
		return path
	}
	return absolute
}
