package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"eventprep/internal/assistant"
	"eventprep/internal/domain"
	"eventprep/web"
)

type Server struct {
	service   *assistant.Service
	startedAt time.Time
}

type runResponse struct {
	*domain.Run
	ReadyToConfirm bool `json:"ready_to_confirm"`
}

func New(service *assistant.Service) http.Handler {
	s := &Server{service: service, startedAt: time.Now()}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/runs", s.listRuns)
	mux.HandleFunc("POST /api/runs", s.createRun)
	mux.HandleFunc("GET /api/runs/{id}", s.getRun)
	mux.HandleFunc("POST /api/runs/{id}/confirm", s.confirmRun)
	mux.HandleFunc("POST /api/runs/{id}/steps/{step}/retry", s.retryStep)

	static := http.FileServer(http.FS(web.Files))
	mux.Handle("GET /", noCacheHTML(static))
	return recoverMiddleware(securityHeaders(logMiddleware(mux)))
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"uptime_seconds": int(time.Since(s.startedAt).Seconds()),
		"model":          "eventprep-local-mock-v1",
	})
}

func (s *Server) createRun(w http.ResponseWriter, r *http.Request) {
	var input domain.PlanInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "请求内容不是有效的 JSON")
		return
	}
	run, err := s.service.CreateRun(input)
	if err != nil {
		handleServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, runResponse{Run: run, ReadyToConfirm: run.ReadyToConfirm()})
}

func (s *Server) getRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.service.GetRun(r.PathValue("id"))
	if err != nil {
		handleServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, runResponse{Run: run, ReadyToConfirm: run.ReadyToConfirm()})
}

func (s *Server) listRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := s.service.ListRuns()
	if err != nil {
		handleServiceError(w, err)
		return
	}
	type historyItem struct {
		ID        string    `json:"id"`
		Title     string    `json:"title"`
		Status    string    `json:"status"`
		Date      string    `json:"date"`
		Budget    int       `json:"budget"`
		UpdatedAt time.Time `json:"updated_at"`
	}
	items := make([]historyItem, 0, len(runs))
	for _, run := range runs {
		if len(items) == 20 {
			break
		}
		title := run.Input.Theme
		if run.Plan != nil {
			title = run.Plan.Title
		}
		items = append(items, historyItem{
			ID:        run.ID,
			Title:     title,
			Status:    run.Status,
			Date:      run.Input.Date,
			Budget:    run.Input.Budget,
			UpdatedAt: run.UpdatedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": items})
}

func (s *Server) confirmRun(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Confirmed bool `json:"confirmed"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "确认请求格式不正确")
		return
	}
	if !body.Confirmed {
		writeError(w, http.StatusBadRequest, "必须明确确认待执行动作")
		return
	}
	run, err := s.service.ConfirmRun(r.PathValue("id"))
	if err != nil {
		handleServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, runResponse{Run: run, ReadyToConfirm: run.ReadyToConfirm()})
}

func (s *Server) retryStep(w http.ResponseWriter, r *http.Request) {
	run, err := s.service.RetryStep(r.PathValue("id"), r.PathValue("step"))
	if err != nil {
		handleServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, runResponse{Run: run, ReadyToConfirm: run.ReadyToConfirm()})
}

func handleServiceError(w http.ResponseWriter, err error) {
	var validationErr *assistant.ValidationError
	var conflictErr *assistant.ConflictError
	switch {
	case errors.As(err, &validationErr):
		writeError(w, http.StatusBadRequest, validationErr.Message)
	case errors.As(err, &conflictErr):
		writeError(w, http.StatusConflict, conflictErr.Message)
	case errors.Is(err, assistant.ErrNotFound):
		writeError(w, http.StatusNotFound, "未找到该筹备任务")
	default:
		log.Printf("request failed: %v", err)
		writeError(w, http.StatusInternalServerError, "服务暂时不可用，请稍后重试")
	}
}

func decodeJSON(r *http.Request, target any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain one JSON value")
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
	writeJSON(w, status, map[string]string{"error": message})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}

func noCacheHTML(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".html") || r.URL.Path == "/" {
			w.Header().Set("Cache-Control", "no-cache")
		}
		next.ServeHTTP(w, r)
	})
}

func logMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		next.ServeHTTP(w, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(started).Round(time.Millisecond))
		}
	})
}

func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("panic: %v", recovered)
				writeError(w, http.StatusInternalServerError, "服务暂时不可用，请稍后重试")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
