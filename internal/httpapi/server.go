package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"followup/internal/engine"
	"followup/internal/models"
	"followup/internal/seed"
	"followup/internal/store"
)

// Server 聚合存储、规则引擎和静态资源。
type Server struct {
	store  *store.Store
	engine *engine.Engine
}

func New(s *store.Store, eng *engine.Engine) *Server {
	return &Server{store: s, engine: eng}
}

// Handler 注册全部 API 路由。
func (s *Server) Handler(staticFS http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/customers", s.listCustomers)
	mux.HandleFunc("GET /api/customers/{id}", s.getCustomer)
	mux.HandleFunc("POST /api/customers/{id}/status", s.changeStatus)
	mux.HandleFunc("GET /api/customers/{id}/communications", s.listCommunications)
	mux.HandleFunc("GET /api/customers/{id}/tasks", s.listTasks)
	mux.HandleFunc("GET /api/calendar", s.calendar)
	mux.HandleFunc("GET /api/suggestions", s.listSuggestions)
	mux.HandleFunc("POST /api/suggestions/generate", s.generate)
	mux.HandleFunc("POST /api/suggestions/{id}/accept", s.accept)
	mux.HandleFunc("POST /api/suggestions/{id}/dismiss", s.dismiss)
	mux.HandleFunc("GET /api/tasks", s.listAllTasks)
	mux.HandleFunc("POST /api/tasks/{id}/revoke", s.revoke)
	mux.HandleFunc("POST /api/tasks/{id}/status", s.taskStatus)
	mux.HandleFunc("POST /api/reset", s.reset)
	mux.Handle("/", staticFS)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, engine.ErrNotRevocable), errors.Is(err, engine.ErrInvalidState):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求体解析失败: " + err.Error()})
		return false
	}
	return true
}

func (s *Server) reset(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Reset(seed.MustLoad()); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "reset"})
}

// revocableTask 附带可撤销标记和提示，便于前端直接渲染。
type revocableTask struct {
	models.Task
	Revocable       bool     `json:"revocable"`
	RevocableReason string   `json:"revocableReason,omitempty"`
	StatusChanged   bool     `json:"statusChanged"`
	Warnings        []string `json:"warnings,omitempty"`
}

func decorateTask(task models.Task, data models.StoreData) revocableTask {
	out := revocableTask{Task: task}
	customer := findCustomer(data.Customers, task.CustomerID)
	changed := customer != nil &&
		(customer.Status == models.StatusChurned || customer.Status == models.StatusConverted)
	out.StatusChanged = changed

	switch {
	case task.Status != models.TaskNotStarted:
		out.Revocable = false
		out.RevocableReason = "任务已开始或结束，不能撤销"
	case changed:
		out.Revocable = true
		out.Warnings = append(out.Warnings,
			"客户状态已变为 "+customer.Status+"，该未开始任务建议撤销")
	default:
		out.Revocable = true
	}
	return out
}

func findCustomer(list []models.Customer, id string) *models.Customer {
	for i := range list {
		if list[i].ID == id {
			return &list[i]
		}
	}
	return nil
}
