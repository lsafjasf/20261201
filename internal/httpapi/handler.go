package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"freshness/internal/service"
)

// Handler 暴露全部 JSON API。
type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

// Routes 注册路由，兼容 Go 1.24 的方法+路径变量路由。
func (h *Handler) Routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/snapshot", h.snapshot)
	mux.HandleFunc("GET /api/rules", h.rules)
	mux.HandleFunc("POST /api/entries", h.createEntry)
	mux.HandleFunc("GET /api/entries/{id}", h.getEntry)
	mux.HandleFunc("POST /api/entries/{id}/review", h.review)
	mux.HandleFunc("POST /api/entries/{id}/clear-manual", h.clearManual)
	mux.HandleFunc("POST /api/sources/{id}/update", h.updateSource)
	mux.HandleFunc("GET /api/audit", h.audit)
	return mux
}

// withClock 支持 ?at=RFC3339 注入模拟时钟，便于演示时间相关规则。
func (h *Handler) withClock(r *http.Request) func() {
	at := r.URL.Query().Get("at")
	if at == "" {
		h.svc.SetClock(time.Time{})
		return func() {}
	}
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return nil
	}
	h.svc.SetClock(t)
	return func() { h.svc.SetClock(time.Time{}) }
}

func (h *Handler) snapshot(w http.ResponseWriter, r *http.Request) {
	if reset := h.withClock(r); reset == nil {
		writeError(w, http.StatusBadRequest, "at 参数必须是 RFC3339 时间")
		return
	} else {
		defer reset()
	}
	writeJSON(w, http.StatusOK, h.svc.Snapshot())
}

func (h *Handler) rules(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.svc.Snapshot().Rules)
}

func (h *Handler) createEntry(w http.ResponseWriter, r *http.Request) {
	var req service.CreateEntryRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	view, err := h.svc.CreateEntry(req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

func (h *Handler) getEntry(w http.ResponseWriter, r *http.Request) {
	view, err := h.svc.EvaluateOne(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *Handler) review(w http.ResponseWriter, r *http.Request) {
	var req service.ReviewRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	view, err := h.svc.Review(r.PathValue("id"), req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *Handler) clearManual(w http.ResponseWriter, r *http.Request) {
	view, err := h.svc.ClearManual(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *Handler) updateSource(w http.ResponseWriter, r *http.Request) {
	var req service.UpdateSourceRequest
	if r.ContentLength != 0 {
		if err := decode(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	view, err := h.svc.UpdateSource(r.PathValue("id"), req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *Handler) audit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	writeJSON(w, http.StatusOK, h.svc.Audit(q.Get("entryId"), q.Get("trigger")))
}

func decode(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return errors.New("请求体不是合法 JSON: " + err.Error())
	}
	return nil
}

func writeJSON(w http.ResponseWriter, code int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeServiceError(w http.ResponseWriter, err error) {
	writeError(w, http.StatusUnprocessableEntity, err.Error())
}
