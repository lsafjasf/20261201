package server

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"time"

	"mailtopic/internal/store"
	"mailtopic/internal/suggest"
)

type Server struct {
	store *store.Store
	mux   *http.ServeMux
}

type errorResponse struct {
	Error string `json:"error"`
}

func New(data *store.Store, assets fs.FS) http.Handler {
	server := &Server{store: data, mux: http.NewServeMux()}
	server.routes(assets)
	return server.middleware(server.mux)
}

func (s *Server) routes(assets fs.FS) {
	s.mux.HandleFunc("GET /api/bootstrap", s.bootstrap)
	s.mux.HandleFunc("PUT /api/draft", s.saveDraft)
	s.mux.HandleFunc("POST /api/draft/accept", s.acceptSubject)
	s.mux.HandleFunc("POST /api/suggest", s.generate)
	s.mux.HandleFunc("GET /api/history", s.history)
	s.mux.HandleFunc("POST /api/history/compare", s.compareHistory)
	s.mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "model": "local-mock"})
	})
	s.mux.Handle("GET /", http.FileServer(http.FS(assets)))
}

func (s *Server) bootstrap(w http.ResponseWriter, _ *http.Request) {
	snapshot := s.store.Snapshot()
	history := s.store.History("")
	writeJSON(w, http.StatusOK, map[string]any{
		"draft":       snapshot.Draft,
		"history":     history,
		"historySize": len(history),
		"model":       "local-mock",
		"serverTime":  time.Now().UTC(),
	})
}

func (s *Server) saveDraft(w http.ResponseWriter, r *http.Request) {
	var update store.DraftUpdate
	if err := decodeJSON(r, &update); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(update.To)+len(update.Cc) > 30 {
		writeError(w, http.StatusBadRequest, "收件人数量过多")
		return
	}
	draft, err := s.store.SaveDraft(update)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "草稿保存失败")
		log.Printf("save draft: %v", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"draft": draft, "savedAt": time.Now().UTC()})
}

func (s *Server) acceptSubject(w http.ResponseWriter, r *http.Request) {
	var request store.AdoptRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(request.Subject) == "" {
		writeError(w, http.StatusBadRequest, "主题不能为空")
		return
	}
	draft, entry, err := s.store.Adopt(request)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "主题采用失败")
		log.Printf("adopt subject: %v", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"draft":        draft,
		"historyEntry": entry,
		"historySize":  len(s.store.History("")),
	})
}

func (s *Server) generate(w http.ResponseWriter, r *http.Request) {
	var input suggest.Input
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(input.Body) == "" {
		writeError(w, http.StatusBadRequest, "请先填写邮件正文")
		return
	}
	history := s.store.History("")
	result := suggest.Generate(input, mapHistory(history))
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	items := s.store.History(query)
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"total": len(items),
		"query": query,
	})
}

func (s *Server) compareHistory(w http.ResponseWriter, r *http.Request) {
	var request struct {
		IDs []string `json:"ids"`
	}
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(request.IDs) < 2 {
		writeError(w, http.StatusBadRequest, "请至少选择 2 条主题进行比较")
		return
	}
	if len(request.IDs) > 5 {
		writeError(w, http.StatusBadRequest, "一次最多比较 5 条主题")
		return
	}
	entries := s.store.HistoryByIDs(request.IDs)
	if len(entries) < 2 {
		writeError(w, http.StatusBadRequest, "所选主题不足 2 条")
		return
	}
	writeJSON(w, http.StatusOK, suggest.Compare(mapHistory(entries)))
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		start := time.Now()
		next.ServeHTTP(w, r)
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Method != http.MethodGet {
			log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
		}
	})
}

func mapHistory(entries []store.HistoryEntry) []suggest.HistoryItem {
	result := make([]suggest.HistoryItem, 0, len(entries))
	for _, entry := range entries {
		item := suggest.HistoryItem{
			ID:           entry.ID,
			Subject:      entry.Subject,
			BodyExcerpt:  entry.BodyExcerpt,
			Source:       entry.Source,
			AdoptedCount: entry.AdoptedCount,
			CreatedAt:    entry.CreatedAt,
		}
		for _, person := range entry.To {
			item.To = append(item.To, suggest.Recipient{Name: person.Name, Email: person.Email})
		}
		result = append(result, item)
	}
	return result
}

func decodeJSON(r *http.Request, target any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(r.Body, 2<<20))
	if err := decoder.Decode(target); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("请求内容为空")
		}
		return errors.New("请求格式不正确")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("encode response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}
