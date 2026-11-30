package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"socialcopy/internal/service"
	"socialcopy/internal/store"
)

type Server struct {
	service *service.Service
	webDir  string
	logger  *slog.Logger
}

type errorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func New(svc *service.Service, webDir string, logger *slog.Logger) http.Handler {
	server := &Server{service: svc, webDir: webDir, logger: logger}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", server.health)
	mux.HandleFunc("GET /api/bootstrap", server.bootstrap)
	mux.HandleFunc("GET /api/campaigns", server.listCampaigns)
	mux.HandleFunc("POST /api/campaigns", server.createCampaign)
	mux.HandleFunc("GET /api/campaigns/{id}", server.getCampaign)
	mux.HandleFunc("PATCH /api/campaigns/{id}/channels/{channel}", server.updateChannel)
	mux.HandleFunc("GET /api/rules", server.listRules)
	mux.HandleFunc("GET /api/rules/{version}", server.getRuleVersion)
	mux.HandleFunc("GET /api/rules/{version}/export", server.exportRuleVersion)
	mux.Handle("/", server.staticFiles())

	return server.withHeaders(server.withLogging(mux))
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) bootstrap(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"campaigns": s.service.List(),
		"rules": map[string]any{
			"active":  s.service.ActiveRules(),
			"history": s.service.RuleSummaries(),
		},
	})
}

func (s *Server) listCampaigns(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"campaigns": s.service.List()})
}

func (s *Server) createCampaign(w http.ResponseWriter, r *http.Request) {
	var input service.CreateInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	campaign, err := s.service.Create(input)
	if err != nil {
		s.handleServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, campaign)
}

func (s *Server) getCampaign(w http.ResponseWriter, r *http.Request) {
	campaign, err := s.service.Get(r.PathValue("id"))
	if err != nil {
		s.handleServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, campaign)
}

func (s *Server) updateChannel(w http.ResponseWriter, r *http.Request) {
	var input service.UpdateInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	campaign, err := s.service.UpdateChannel(r.PathValue("id"), r.PathValue("channel"), input)
	if err != nil {
		s.handleServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, campaign)
}

func (s *Server) listRules(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"active":  s.service.ActiveRules(),
		"history": s.service.RuleSummaries(),
	})
}

func (s *Server) getRuleVersion(w http.ResponseWriter, r *http.Request) {
	version, err := s.service.RuleVersion(r.PathValue("version"))
	if err != nil {
		s.handleServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, version)
}

func (s *Server) exportRuleVersion(w http.ResponseWriter, r *http.Request) {
	version, err := s.service.RuleVersion(r.PathValue("version"))
	if err != nil {
		s.handleServiceError(w, err)
		return
	}
	data, err := json.MarshalIndent(version, "", "  ")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "encode_failed", "规则版本导出失败。")
		return
	}
	data = append(data, '\n')
	filename := fmt.Sprintf("channel-rules-%s.json", sanitizeFilename(version.Version))
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "campaign_not_found", "找不到该项目。")
	case errors.Is(err, store.ErrChannelNotFound):
		writeError(w, http.StatusNotFound, "channel_not_found", "该项目没有这个渠道版本。")
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "revision_conflict", "项目已被其他操作更新，请刷新后重试。")
	case errors.Is(err, service.ErrRuleVersion):
		writeError(w, http.StatusNotFound, "rule_not_found", "找不到该渠道规则版本。")
	default:
		s.logger.Error("request failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务暂时不可用。")
	}
}

func (s *Server) staticFiles() http.Handler {
	files := http.FileServer(http.Dir(s.webDir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeError(w, http.StatusNotFound, "not_found", "接口不存在。")
			return
		}
		if r.URL.Path == "/" {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFile(w, r, filepath.Join(s.webDir, "index.html"))
			return
		}
		files.ServeHTTP(w, r)
	})
}

func (s *Server) withHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'self'; img-src 'self' data:")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		s.logger.Info("http request",
			"method", r.Method,
			"path", r.URL.Path,
			"duration", time.Since(start).Round(time.Millisecond),
		)
	})
}

func decodeJSON(r *http.Request, destination any) error {
	if contentType := r.Header.Get("Content-Type"); contentType != "" &&
		!strings.Contains(contentType, "application/json") {
		return fmt.Errorf("Content-Type 必须是 application/json")
	}
	reader := io.LimitReader(r.Body, 1<<20)
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return fmt.Errorf("请求 JSON 无法解析：%w", err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return fmt.Errorf("请求中只能包含一个 JSON 对象")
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
	writeJSON(w, status, errorResponse{Code: code, Message: message})
}

func sanitizeFilename(value string) string {
	cleaned := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			return r
		case r >= 'A' && r <= 'Z':
			return r
		case r >= '0' && r <= '9':
			return r
		case r == '.', r == '-', r == '_':
			return r
		default:
			return '-'
		}
	}, value)
	if cleaned == "" {
		return "rules"
	}
	return cleaned
}
