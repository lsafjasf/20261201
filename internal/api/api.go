// Package api 用 net/http 标准库暴露工作台的 JSON 接口。
package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"feedbackbench/internal/model"
	"feedbackbench/internal/store"
)

// Handler 持有存储并注册全部 HTTP 路由。
type Handler struct {
	store *store.Store
	mux   *http.ServeMux
}

// New 创建 Handler 并注册路由。
func New(st *store.Store) *Handler {
	h := &Handler{store: st, mux: http.NewServeMux()}
	h.mux.HandleFunc("GET /api/state", h.handleState)
	h.mux.HandleFunc("POST /api/feedback/import", h.handleImport)
	h.mux.HandleFunc("POST /api/clusters/{id}/rename", h.handleRename)
	h.mux.HandleFunc("POST /api/clusters/{id}/ignore", h.handleIgnore)
	h.mux.HandleFunc("POST /api/clusters/merge", h.handleMerge)
	h.mux.HandleFunc("POST /api/reset", h.handleReset)
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

func (h *Handler) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.store.Snapshot())
}

type importRequest struct {
	Feedback []model.RawFeedback `json:"feedback"`
}

type importResponse struct {
	Imported int `json:"imported"`
}

func (h *Handler) handleImport(w http.ResponseWriter, r *http.Request) {
	var req importRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是有效的 JSON: "+err.Error())
		return
	}
	if len(req.Feedback) == 0 {
		writeError(w, http.StatusBadRequest, "请至少提供一条反馈")
		return
	}
	imported, err := h.store.Import(req.Feedback)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrEmptyContent) {
			status = http.StatusBadRequest
		}
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, importResponse{Imported: imported})
}

type renameRequest struct {
	Name string `json:"name"`
}

func (h *Handler) handleRename(w http.ResponseWriter, r *http.Request) {
	var req renameRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是有效的 JSON: "+err.Error())
		return
	}
	if err := h.store.Rename(r.PathValue("id"), req.Name); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type ignoreRequest struct {
	Ignored bool `json:"ignored"`
}

func (h *Handler) handleIgnore(w http.ResponseWriter, r *http.Request) {
	var req ignoreRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是有效的 JSON: "+err.Error())
		return
	}
	if err := h.store.Ignore(r.PathValue("id"), req.Ignored); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type mergeRequest struct {
	TargetID string `json:"targetId"`
	SourceID string `json:"sourceId"`
}

func (h *Handler) handleMerge(w http.ResponseWriter, r *http.Request) {
	var req mergeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是有效的 JSON: "+err.Error())
		return
	}
	if req.TargetID == "" || req.SourceID == "" {
		writeError(w, http.StatusBadRequest, "targetId 和 sourceId 均不能为空")
		return
	}
	if err := h.store.Merge(req.TargetID, req.SourceID); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) handleReset(w http.ResponseWriter, r *http.Request) {
	if err := h.store.Reset(); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func decodeJSON(r *http.Request, target any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func writeStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "主题不存在或已被合并")
		return
	}
	writeError(w, http.StatusBadRequest, err.Error())
}

type errorBody struct {
	Error string `json:"error"`
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorBody{Error: message})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
