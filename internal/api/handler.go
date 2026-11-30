package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"policy-diff/internal/diff"
	"policy-diff/internal/model"
	"policy-diff/internal/store"
)

// Handler 持有存储与模型客户端，提供全部 HTTP 接口。
type Handler struct {
	Store  *store.Store
	Model  *model.Client
	Static http.Handler
}

// Mux 注册路由并返回复用的 ServeMux。
func (h *Handler) Mux() *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/documents", h.listDocuments)
	mux.HandleFunc("POST /api/documents", h.createDocument)
	mux.HandleFunc("GET /api/documents/{id}", h.getDocument)
	mux.HandleFunc("GET /api/comparisons", h.listComparisons)
	mux.HandleFunc("POST /api/comparisons", h.createComparison)
	mux.HandleFunc("GET /api/comparisons/{id}", h.getComparison)
	mux.HandleFunc("POST /api/comparisons/{id}/groups/{gid}/explain", h.reexplain)

	if h.Static != nil {
		mux.Handle("/", h.Static)
	}
	return mux
}

type documentRequest struct {
	Title   string `json:"title"`
	Content string `json:"content"`
	Source  string `json:"source"`
}

func (h *Handler) listDocuments(w http.ResponseWriter, r *http.Request) {
	docs, err := h.Store.ListDocuments()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, docs)
}

func (h *Handler) createDocument(w http.ResponseWriter, r *http.Request) {
	var req documentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	req.Content = strings.TrimSpace(req.Content)
	if req.Title == "" || req.Content == "" {
		writeError(w, http.StatusBadRequest, errors.New("title 和 content 不能为空"))
		return
	}
	if req.Source == "" {
		req.Source = "upload"
	}
	doc := &store.Document{
		ID:        store.NewID("doc"),
		Title:     req.Title,
		Source:    req.Source,
		Content:   req.Content,
		CreatedAt: time.Now(),
	}
	doc.Preamble, doc.Clauses = diff.SplitClauses(req.Content)
	if err := h.Store.SaveDocument(doc); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, doc)
}

func (h *Handler) getDocument(w http.ResponseWriter, r *http.Request) {
	doc, err := h.Store.GetDocument(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

type comparisonRequest struct {
	OldDocID string `json:"oldDocId"`
	NewDocID string `json:"newDocId"`
}

func (h *Handler) listComparisons(w http.ResponseWriter, r *http.Request) {
	list, err := h.Store.ListComparisons()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) createComparison(w http.ResponseWriter, r *http.Request) {
	var req comparisonRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	oldDoc, err := h.Store.GetDocument(req.OldDocID)
	if err != nil {
		writeError(w, http.StatusBadRequest, errors.New("旧版制度文档不存在: "+req.OldDocID))
		return
	}
	newDoc, err := h.Store.GetDocument(req.NewDocID)
	if err != nil {
		writeError(w, http.StatusBadRequest, errors.New("新版制度文档不存在: "+req.NewDocID))
		return
	}

	pairs, groups, stats := diff.Align(oldDoc, newDoc)
	cmp := &store.Comparison{
		ID:        store.NewID("cmp"),
		OldDocID:  oldDoc.ID,
		NewDocID:  newDoc.ID,
		OldTitle:  oldDoc.Title,
		NewTitle:  newDoc.Title,
		Pairs:     pairs,
		Groups:    groups,
		Stats:     stats,
		CreatedAt: time.Now(),
	}
	h.fillExplanations(r, cmp)

	if err := h.Store.SaveComparison(cmp); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, cmp)
}

func (h *Handler) getComparison(w http.ResponseWriter, r *http.Request) {
	cmp, err := h.Store.GetComparison(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, cmp)
}

func (h *Handler) reexplain(w http.ResponseWriter, r *http.Request) {
	cmp, err := h.Store.GetComparison(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	gid := r.PathValue("gid")
	for i := range cmp.Groups {
		if strconv.Itoa(cmp.Groups[i].ID) != gid {
			continue
		}
		h.explainOne(r, cmp, &cmp.Groups[i])
		if err := h.Store.SaveComparison(cmp); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, cmp.Groups[i])
		return
	}
	writeError(w, http.StatusNotFound, errors.New("变化分组不存在: "+gid))
}

// fillExplanations 在创建对照时即为每组变化生成说明。
func (h *Handler) fillExplanations(r *http.Request, cmp *store.Comparison) {
	for i := range cmp.Groups {
		h.explainOne(r, cmp, &cmp.Groups[i])
	}
}

func (h *Handler) explainOne(r *http.Request, cmp *store.Comparison, group *store.Group) {
	input := model.BuildInput(cmp.Pairs, *group)
	result, source, err := h.Model.Explain(r.Context(), input)
	if err != nil {
		result = model.Generate(input)
		source = "mock"
	}
	group.Title = result.Title
	group.Summary = result.Summary
	group.Explanation = result.Explanation
	group.Source = source
	group.ExplainedAt = time.Now()
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
