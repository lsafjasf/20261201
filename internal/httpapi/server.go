package httpapi

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"contentreview/internal/contentreview"
)

type Server struct {
	service *contentreview.Service
	webDir  string
	logger  *slog.Logger
}

func New(service *contentreview.Service, webDir string, logger *slog.Logger) http.Handler {
	server := &Server{service: service, webDir: webDir, logger: logger}
	return server.routes()
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/meta", s.meta)
	mux.HandleFunc("GET /api/articles", s.listArticles)
	mux.HandleFunc("POST /api/articles", s.createArticle)
	mux.HandleFunc("GET /api/articles/{id}", s.getArticle)
	mux.HandleFunc("PUT /api/articles/{id}", s.updateArticle)
	mux.HandleFunc("POST /api/articles/{id}/reviews", s.runReview)
	mux.HandleFunc("POST /api/articles/{id}/findings/{findingID}/ignore", s.ignoreFinding)
	mux.HandleFunc("POST /api/articles/{id}/findings/{findingID}/restore", s.restoreFinding)
	mux.HandleFunc("GET /api/articles/{id}/runs", s.listRuns)
	mux.HandleFunc("GET /", s.static)
	return s.middleware(mux)
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("X-Content-Type-Options", "nosniff")
		writer.Header().Set("Referrer-Policy", "same-origin")
		if strings.HasPrefix(request.URL.Path, "/api/") {
			writer.Header().Set("Cache-Control", "no-store")
		}
		defer func() {
			if recovered := recover(); recovered != nil {
				s.logger.Error("request panic", "panic", recovered, "path", request.URL.Path)
				writeError(writer, http.StatusInternalServerError, "internal_error", "服务暂时不可用")
			}
		}()
		next.ServeHTTP(writer, request)
	})
}

func (s *Server) health(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{
		"ok":        true,
		"checkedAt": time.Now().UTC(),
	})
}

func (s *Server) meta(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, s.service.Meta())
}

func (s *Server) listArticles(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{"articles": s.service.ListArticles()})
}

func (s *Server) getArticle(writer http.ResponseWriter, request *http.Request) {
	detail, err := s.service.GetArticle(request.PathValue("id"))
	if err != nil {
		s.writeServiceError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, detail)
}

func (s *Server) createArticle(writer http.ResponseWriter, request *http.Request) {
	var input contentreview.ArticleInput
	if err := decodeJSON(request, &input); err != nil {
		s.writeServiceError(writer, err)
		return
	}
	detail, err := s.service.CreateArticle(input)
	if err != nil {
		s.writeServiceError(writer, err)
		return
	}
	writeJSON(writer, http.StatusCreated, detail)
}

func (s *Server) updateArticle(writer http.ResponseWriter, request *http.Request) {
	var input contentreview.ArticleUpdate
	if err := decodeJSON(request, &input); err != nil {
		s.writeServiceError(writer, err)
		return
	}
	result, err := s.service.UpdateArticle(request.PathValue("id"), input)
	if err != nil {
		s.writeServiceError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, result)
}

func (s *Server) runReview(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		Channels []contentreview.Channel `json:"channels"`
		Trigger  string                  `json:"trigger"`
	}
	if err := decodeJSON(request, &input); err != nil {
		s.writeServiceError(writer, err)
		return
	}
	result, err := s.service.RunReview(request.PathValue("id"), input.Channels, input.Trigger)
	if err != nil {
		s.writeServiceError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, result)
}

func (s *Server) ignoreFinding(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		Reason string `json:"reason"`
		Actor  string `json:"actor"`
	}
	if err := decodeJSON(request, &input); err != nil {
		s.writeServiceError(writer, err)
		return
	}
	detail, err := s.service.IgnoreFinding(
		request.PathValue("id"),
		request.PathValue("findingID"),
		input.Reason,
		input.Actor,
	)
	if err != nil {
		s.writeServiceError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, detail)
}

func (s *Server) restoreFinding(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		Reason string `json:"reason"`
		Actor  string `json:"actor"`
	}
	if request.ContentLength != 0 {
		if err := decodeJSON(request, &input); err != nil {
			s.writeServiceError(writer, err)
			return
		}
	}
	detail, err := s.service.RestoreFinding(
		request.PathValue("id"),
		request.PathValue("findingID"),
		input.Reason,
		input.Actor,
	)
	if err != nil {
		s.writeServiceError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, detail)
}

func (s *Server) listRuns(writer http.ResponseWriter, request *http.Request) {
	detail, err := s.service.GetArticle(request.PathValue("id"))
	if err != nil {
		s.writeServiceError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"runs": detail.Runs})
}

func (s *Server) static(writer http.ResponseWriter, request *http.Request) {
	if strings.HasPrefix(request.URL.Path, "/api/") {
		writeError(writer, http.StatusNotFound, "not_found", "接口不存在")
		return
	}
	if request.URL.Path == "/" {
		writer.Header().Set("Cache-Control", "no-cache")
	}
	http.FileServer(http.Dir(s.webDir)).ServeHTTP(writer, request)
}
