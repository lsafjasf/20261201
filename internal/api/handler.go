package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"summaryapp/internal/model"
	"summaryapp/internal/store"
)

// Handler 持有服务依赖并注册路由。
type Handler struct {
	service *Service
	store   *store.Store
}

func NewHandler(service *Service, st *store.Store) *Handler {
	return &Handler{service: service, store: st}
}

// Routes 注册全部 JSON API。
func (h *Handler) Routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/article", h.getArticle)
	mux.HandleFunc("PUT /api/article/body", h.updateBody)
	mux.HandleFunc("POST /api/summaries/{length}/regenerate", h.regenerate)
	mux.HandleFunc("POST /api/summaries/{length}/lock", h.setLock)
	mux.HandleFunc("PUT /api/summaries/{length}/edit", h.saveEdit)
	mux.HandleFunc("POST /api/summaries/{length}/recheck", h.recheck)
	mux.HandleFunc("GET /api/compare", h.compare)
	mux.HandleFunc("GET /api/operations", h.operations)
	return mux
}

func (h *Handler) getArticle(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.store.Snapshot())
}

type bodyRequest struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

func (h *Handler) updateBody(w http.ResponseWriter, r *http.Request) {
	var req bodyRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Body) == "" {
		writeError(w, http.StatusBadRequest, "正文不能为空")
		return
	}
	article, err := h.service.UpdateBody(req.Title, req.Body)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, article)
}

type regenerateRequest struct {
	Force bool `json:"force"`
}

func (h *Handler) regenerate(w http.ResponseWriter, r *http.Request) {
	length, ok := parseLen(w, r)
	if !ok {
		return
	}
	var req regenerateRequest
	if r.ContentLength > 0 {
		if err := decode(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	article, err := h.service.Regenerate(length, req.Force)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, article)
}

type lockRequest struct {
	Locked bool `json:"locked"`
}

func (h *Handler) setLock(w http.ResponseWriter, r *http.Request) {
	length, ok := parseLen(w, r)
	if !ok {
		return
	}
	var req lockRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	article, err := h.service.SetLock(length, req.Locked)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, article)
}

type editRequest struct {
	Content string `json:"content"`
}

func (h *Handler) saveEdit(w http.ResponseWriter, r *http.Request) {
	length, ok := parseLen(w, r)
	if !ok {
		return
	}
	var req editRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	article, err := h.service.SaveEdit(length, req.Content)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, article)
}

func (h *Handler) recheck(w http.ResponseWriter, r *http.Request) {
	length, ok := parseLen(w, r)
	if !ok {
		return
	}
	var req editRequest
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	fact, coverage := h.service.Recheck(length, req.Content)
	writeJSON(w, http.StatusOK, map[string]any{
		"length":   length,
		"fact":     fact,
		"coverage": coverage,
	})
}

func (h *Handler) compare(w http.ResponseWriter, r *http.Request) {
	left := model.SummaryLen(r.URL.Query().Get("left"))
	right := model.SummaryLen(r.URL.Query().Get("right"))
	if !validLen(left) || !validLen(right) {
		writeError(w, http.StatusBadRequest, "非法的长度参数")
		return
	}
	writeJSON(w, http.StatusOK, h.service.Compare(left, right))
}

func (h *Handler) operations(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.store.Operations())
}

func parseLen(w http.ResponseWriter, r *http.Request) (model.SummaryLen, bool) {
	length := model.SummaryLen(r.PathValue("length"))
	if !validLen(length) {
		writeError(w, http.StatusBadRequest, "非法的摘要长度: "+string(length))
		return "", false
	}
	return length, true
}

func validLen(length model.SummaryLen) bool {
	for _, candidate := range model.AllLens() {
		if candidate == length {
			return true
		}
	}
	return false
}

func decode(r *http.Request, target any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return errors.New("请求体解析失败: " + err.Error())
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
