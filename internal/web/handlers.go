package web

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"strconv"

	"docsearch/internal/store"
)

//go:embed all:static
var staticFS embed.FS

// Router builds the complete HTTP mux including the embedded SPA.
func (a *App) Router() (http.Handler, error) {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/config", a.handleGetConfig)
	mux.HandleFunc("PUT /api/config", a.handlePutConfig)
	mux.HandleFunc("POST /api/index/build", a.handleBuild)
	mux.HandleFunc("GET /api/index/progress", a.handleProgress)
	mux.HandleFunc("GET /api/index/stale", a.handleStale)
	mux.HandleFunc("GET /api/search", a.handleSearch)
	mux.HandleFunc("POST /api/searches", a.handleSaveSearch)
	mux.HandleFunc("GET /api/searches", a.handleListSaved)
	mux.HandleFunc("DELETE /api/searches/{id}", a.handleDeleteSaved)
	mux.HandleFunc("GET /api/file", a.handleOpenFile)

	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		return nil, err
	}
	mux.Handle("GET /", http.FileServerFS(sub))
	return mux, nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (a *App) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	cfg, err := a.GetConfig()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	idx, _ := a.Store.LoadIndex()
	writeJSON(w, http.StatusOK, map[string]any{
		"config":     cfg,
		"indexed":    idx.Root != "",
		"index_info": indexInfo(idx),
		"building":   a.IsBuilding(),
	})
}

func (a *App) handlePutConfig(w http.ResponseWriter, r *http.Request) {
	var cfg store.ConfigDoc
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	saved, err := a.SetConfig(cfg)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message": "配置已保存",
		"config":  saved,
	})
}

func (a *App) handleBuild(w http.ResponseWriter, r *http.Request) {
	if err := a.StartBuild(); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"message": "索引构建已开始"})
}

func (a *App) handleProgress(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.Progress())
}

func (a *App) handleStale(w http.ResponseWriter, r *http.Request) {
	report, idx, err := a.Stale()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"report":     report,
		"index_info": indexInfo(idx),
	})
}

func (a *App) handleSearch(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("q")
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 100 {
			limit = n
		}
	}
	results, keywords, warning, err := a.Search(r.Context(), query, limit)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"query":    query,
		"keywords": keywords,
		"warning":  warning,
		"count":    len(results),
		"results":  results,
	})
}

type saveRequest struct {
	Query    string      `json:"query"`
	Keywords []string    `json:"keywords"`
	Results  []store.Hit `json:"results"`
}

func (a *App) handleSaveSearch(w http.ResponseWriter, r *http.Request) {
	var req saveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if req.Query == "" {
		writeErr(w, http.StatusBadRequest, "查询内容不能为空")
		return
	}
	saved, err := a.SaveSearch(req.Query, req.Keywords, req.Results)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"message": "检索结果已保存",
		"item":    saved,
	})
}

func (a *App) handleListSaved(w http.ResponseWriter, r *http.Request) {
	doc, err := a.Store.LoadSaved()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (a *App) handleDeleteSaved(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的记录 ID")
		return
	}
	if err := a.Store.DeleteSaved(id); err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "已删除保存记录 #" + strconv.Itoa(id)})
}

func (a *App) handleOpenFile(w http.ResponseWriter, r *http.Request) {
	rel := r.URL.Query().Get("path")
	if rel == "" {
		writeErr(w, http.StatusBadRequest, "缺少 path 参数")
		return
	}
	abs, data, err := a.OpenFile(rel)
	if err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"abs_path": abs,
		"rel_path": rel,
		"content":  string(data),
		"size":     len(data),
	})
}

func indexInfo(idx store.IndexDoc) map[string]any {
	if idx.Root == "" {
		return map[string]any{"exists": false}
	}
	return map[string]any{
		"exists":     true,
		"root":       idx.Root,
		"built_at":   idx.BuiltAt.Format("2006-01-02 15:04:05"),
		"file_count": idx.FileCount,
		"para_count": idx.ParaCount,
	}
}
