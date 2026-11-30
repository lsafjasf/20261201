package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"

	"reviewloop/internal/review"
)

type Worker interface {
	Wake()
}

type Server struct {
	store  *review.Store
	worker Worker
	logger *slog.Logger
	mux    *http.ServeMux
}

type taskView struct {
	review.Task
	Summary review.Summary `json:"summary"`
}

func NewServer(store *review.Store, worker Worker, static fs.FS, logger *slog.Logger) (http.Handler, error) {
	if store == nil {
		return nil, errors.New("review store is required")
	}
	if worker == nil {
		return nil, errors.New("review worker is required")
	}
	if static == nil {
		return nil, errors.New("static file system is required")
	}
	if logger == nil {
		logger = slog.Default()
	}

	server := &Server{
		store:  store,
		worker: worker,
		logger: logger,
		mux:    http.NewServeMux(),
	}
	server.routes(static)
	return server.securityHeaders(server.mux), nil
}

func (s *Server) routes(static fs.FS) {
	s.mux.HandleFunc("GET /api/health", s.health)
	s.mux.HandleFunc("GET /api/tasks", s.listTasks)
	s.mux.HandleFunc("POST /api/tasks", s.createTask)
	s.mux.HandleFunc("GET /api/tasks/{taskID}", s.getTask)
	s.mux.HandleFunc("PATCH /api/tasks/{taskID}/findings/{findingID}", s.updateFinding)
	s.mux.Handle("GET /", http.FileServerFS(static))
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	s.writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) listTasks(w http.ResponseWriter, _ *http.Request) {
	tasks := s.store.ListTasks()
	views := make([]taskView, 0, len(tasks))
	for _, task := range tasks {
		views = append(views, viewOf(task))
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"tasks": views})
}

func (s *Server) createTask(w http.ResponseWriter, r *http.Request) {
	var input review.CreateTaskInput
	if err := s.readJSON(w, r, &input); err != nil {
		return
	}

	task, err := s.store.CreateTask(input)
	if err != nil {
		s.handleStoreError(w, err)
		return
	}
	s.worker.Wake()
	w.Header().Set("Location", "/api/tasks/"+task.ID)
	s.writeJSON(w, http.StatusAccepted, map[string]any{"task": viewOf(task)})
}

func (s *Server) getTask(w http.ResponseWriter, r *http.Request) {
	task, err := s.store.GetTask(r.PathValue("taskID"))
	if err != nil {
		s.handleStoreError(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"task": viewOf(task)})
}

func (s *Server) updateFinding(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Decision string `json:"decision"`
	}
	if err := s.readJSON(w, r, &input); err != nil {
		return
	}

	decision := review.Decision(strings.ToLower(strings.TrimSpace(input.Decision)))
	task, finding, err := s.store.SetFindingDecision(
		r.PathValue("taskID"),
		r.PathValue("findingID"),
		decision,
	)
	if err != nil {
		s.handleStoreError(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"task":    viewOf(task),
		"finding": finding,
	})
}

func viewOf(task review.Task) taskView {
	return taskView{Task: task, Summary: task.Summary()}
}

func (s *Server) readJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			s.writeError(w, http.StatusRequestEntityTooLarge, "请求体不能超过 1 MiB")
		} else if errors.Is(err, io.EOF) {
			s.writeError(w, http.StatusBadRequest, "请求体不能为空")
		} else {
			s.writeError(w, http.StatusBadRequest, "请求 JSON 无效: "+err.Error())
		}
		return err
	}

	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		s.writeError(w, http.StatusBadRequest, "请求体只能包含一个 JSON 对象")
		return errors.New("multiple JSON values")
	}
	return nil
}

func (s *Server) handleStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, review.ErrNotFound):
		s.writeError(w, http.StatusNotFound, "任务或问题不存在")
	case errors.Is(err, review.ErrConflict):
		s.writeError(w, http.StatusConflict, "任务当前状态不允许此操作")
	case errors.Is(err, review.ErrInvalidDecision):
		s.writeError(w, http.StatusBadRequest, "decision 只能是 accepted 或 ignored")
	case errors.Is(err, review.ErrInvalidTaskInput):
		s.writeError(w, http.StatusBadRequest, err.Error())
	default:
		s.logger.Error("review store operation failed", "error", err)
		s.writeError(w, http.StatusInternalServerError, "服务暂时无法保存数据")
	}
}

func (s *Server) writeError(w http.ResponseWriter, status int, message string) {
	s.writeJSON(w, status, map[string]any{
		"error": map[string]string{"message": message},
	})
}

func (s *Server) writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		s.logger.Error("encode JSON response", "error", fmt.Errorf("%w", err))
	}
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}
