package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"
)

type server struct {
	st *store
}

func main() {
	st, err := openStore("data")
	if err != nil {
		log.Fatal(err)
	}
	srv := &server{st: st}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/parse", srv.handleParse)
	mux.HandleFunc("POST /api/estimate", srv.handleEstimate)
	mux.HandleFunc("POST /api/apply", srv.handleApply)
	mux.HandleFunc("GET /api/documents", srv.handleListDocs)
	mux.HandleFunc("POST /api/documents", srv.handleAddDoc)
	mux.HandleFunc("GET /api/filters", srv.handleListFilters)
	mux.HandleFunc("POST /api/filters", srv.handleSaveFilter)
	mux.HandleFunc("DELETE /api/filters/{id}", srv.handleDeleteFilter)
	mux.HandleFunc("GET /api/shared/{token}", srv.handleShared)
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "static/index.html")
	})

	addr := ":8080"
	log.Printf("自然语言资料筛选器已启动: http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return false
	}
	return true
}

func newID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// handleParse 解析自然语言，返回可编辑条件树、预计范围、歧义与未识别字段。
func (s *server) handleParse(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Query          string            `json:"query"`
		Clarifications map[string]string `json:"clarifications"`
	}
	if !decode(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Query) == "" {
		writeErr(w, http.StatusBadRequest, "查询不能为空")
		return
	}
	m := &MockModel{Docs: s.st.Documents(), Now: time.Now()}
	writeJSON(w, http.StatusOK, m.Parse(req.Query, req.Clarifications))
}

// handleEstimate 对编辑后的条件树重新估算范围。
func (s *server) handleEstimate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Tree *Node `json:"tree"`
	}
	if !decode(w, r, &req) {
		return
	}
	docs := s.st.Documents()
	unknown := Validate(req.Tree)
	if len(unknown) > 0 {
		writeJSON(w, http.StatusOK, map[string]any{
			"blocked": true, "unknown_fields": unknown, "total": len(docs),
		})
		return
	}
	matched, err := Apply(req.Tree, docs)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"blocked": false, "estimate": len(matched), "total": len(docs),
	})
}

// handleApply 应用条件树；存在未识别字段时拒绝执行。
func (s *server) handleApply(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Tree *Node `json:"tree"`
	}
	if !decode(w, r, &req) {
		return
	}
	matched, err := Apply(req.Tree, s.st.Documents())
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"documents": matched, "count": len(matched)})
}

func (s *server) handleListDocs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"documents": s.st.Documents()})
}

// handleAddDoc 新增源资料；保存的筛选会自动重算。
func (s *server) handleAddDoc(w http.ResponseWriter, r *http.Request) {
	var d Document
	if !decode(w, r, &d) {
		return
	}
	if d.ID == "" {
		d.ID = "d" + newID()
	}
	if d.Title == "" || d.Author == "" || d.Date == "" {
		writeErr(w, http.StatusBadRequest, "title、author、date 为必填")
		return
	}
	if err := s.st.AddDocument(d); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"document": d, "filters": s.st.Filters(),
	})
}

func (s *server) handleListFilters(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"filters": s.st.Filters()})
}

// handleSaveFilter 保存筛选并生成共享令牌。
func (s *server) handleSaveFilter(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name  string `json:"name"`
		Query string `json:"query"`
		Tree  *Node  `json:"tree"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Name == "" || req.Tree == nil {
		writeErr(w, http.StatusBadRequest, "name 与 tree 为必填")
		return
	}
	if unknown := Validate(req.Tree); len(unknown) > 0 {
		writeErr(w, http.StatusUnprocessableEntity,
			"存在未识别字段，无法保存: "+strings.Join(unknown, ", "))
		return
	}
	f := &SavedFilter{
		ID: newID(), Name: req.Name, Query: req.Query,
		Tree: req.Tree, ShareToken: newID(),
	}
	if err := s.st.SaveFilter(f); err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, f)
}

func (s *server) handleDeleteFilter(w http.ResponseWriter, r *http.Request) {
	if !s.st.DeleteFilter(r.PathValue("id")) {
		writeErr(w, http.StatusNotFound, "筛选不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// handleShared 通过共享令牌读取筛选及其当前命中结果。
func (s *server) handleShared(w http.ResponseWriter, r *http.Request) {
	f := s.st.FilterByToken(r.PathValue("token"))
	if f == nil {
		writeErr(w, http.StatusNotFound, "共享链接无效")
		return
	}
	matched, err := Apply(f.Tree, s.st.Documents())
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"filter": f, "documents": matched, "count": len(matched),
	})
}
