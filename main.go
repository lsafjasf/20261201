package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

//go:embed web/* data/articles.json
var embeddedFiles embed.FS

func main() {
	articles, err := loadArticles()
	if err != nil {
		log.Fatalf("load articles: %v", err)
	}

	dataPath := os.Getenv("RESEARCHMAP_DATA")
	if dataPath == "" {
		dataPath = "data/maps.json"
	}
	store, err := NewMapStore(dataPath, articles)
	if err != nil {
		log.Fatalf("open map store: %v", err)
	}
	if len(store.List()) == 0 {
		if _, err := seedDemoMap(store, articles); err != nil {
			log.Fatalf("seed demo map: %v", err)
		}
	}

	app := &App{store: store, articles: articles}
	server := &http.Server{
		Addr:              ":" + envOr("PORT", "8080"),
		Handler:           app.routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("research map listening on http://localhost%s", server.Addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func loadArticles() ([]Article, error) {
	data, err := embeddedFiles.ReadFile("data/articles.json")
	if err != nil {
		return nil, err
	}
	var articles []Article
	if err := json.Unmarshal(data, &articles); err != nil {
		return nil, err
	}
	return articles, nil
}

func seedDemoMap(store *MapStore, articles []Article) (TopicMap, error) {
	ids := []string{"a01", "a02", "a03", "a04", "a05", "a06", "a07", "a08", "a09", "a10"}
	selected := make([]Article, 0, len(ids))
	index := make(map[string]Article, len(articles))
	for _, article := range articles {
		index[article.ID] = article
	}
	for _, id := range ids {
		if article, ok := index[id]; ok {
			selected = append(selected, article)
		}
	}
	topicMap := GenerateMap(selected, "AI 辅助科研：证据如何组织")
	// Keep the demo identifiers stable so bookmarked links remain useful.
	topicMap.ID = "map-demo"
	topicMap.CreatedAt = time.Now().UTC()
	topicMap.UpdatedAt = topicMap.CreatedAt
	if err := store.Add(topicMap); err != nil {
		return TopicMap{}, err
	}
	return topicMap, nil
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

type App struct {
	store    *MapStore
	articles []Article
}

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	staticFS, _ := fs.Sub(embeddedFiles, "web")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))
	mux.HandleFunc("GET /", a.serveIndex)
	mux.HandleFunc("GET /api/health", a.handleHealth)
	mux.HandleFunc("GET /api/articles", a.handleArticles)
	mux.HandleFunc("GET /api/maps", a.handleMaps)
	mux.HandleFunc("GET /api/maps/{id}", a.handleMap)
	mux.HandleFunc("POST /api/maps/generate", a.handleGenerate)
	mux.HandleFunc("PUT /api/maps/{id}/layout", a.handleLayout)
	mux.HandleFunc("POST /api/maps/{id}/merge", a.handleMerge)
	mux.HandleFunc("DELETE /api/maps/{id}/topics/{topicID}/links/{articleID}", a.handleDeleteLink)
	return logRequests(mux)
}

func (a *App) serveIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	data, err := embeddedFiles.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "page unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
		}
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
}

func writeAPIError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeAPIError(w, http.StatusBadRequest, "请求内容格式不正确")
		return false
	}
	return true
}

func (a *App) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "model": "local-mock-v1"})
}

func (a *App) handleArticles(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"articles": a.articles,
		"total":    len(a.articles),
	})
}

func (a *App) handleMaps(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"maps": a.store.List()})
}

func (a *App) handleMap(w http.ResponseWriter, r *http.Request) {
	topicMap, err := a.store.Get(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"map": topicMap})
}

func (a *App) handleGenerate(w http.ResponseWriter, r *http.Request) {
	var request GenerateRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if len(request.ArticleIDs) == 0 {
		writeAPIError(w, http.StatusBadRequest, "请至少选择一篇资料")
		return
	}
	if len(request.ArticleIDs) > 50 {
		writeAPIError(w, http.StatusBadRequest, "一次最多选择 50 篇资料")
		return
	}
	if len([]rune(strings.TrimSpace(request.Title))) > 80 {
		writeAPIError(w, http.StatusBadRequest, "地图标题不能超过 80 个字符")
		return
	}

	seen := make(map[string]bool)
	selected := make([]Article, 0, len(request.ArticleIDs))
	for _, id := range request.ArticleIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		article, ok := a.store.Article(id)
		if !ok {
			writeAPIError(w, http.StatusBadRequest, fmt.Sprintf("未知资料：%s", id))
			return
		}
		selected = append(selected, article)
	}

	topicMap, err := a.store.CreateFromArticles(selected, strings.TrimSpace(request.Title))
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "生成主题地图失败")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"map": topicMap})
}

func (a *App) handleLayout(w http.ResponseWriter, r *http.Request) {
	var update LayoutUpdate
	if !decodeJSON(w, r, &update) {
		return
	}
	topicMap, err := a.store.UpdateLayout(r.PathValue("id"), update)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"map": topicMap})
}

func (a *App) handleMerge(w http.ResponseWriter, r *http.Request) {
	var request MergeRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.SourceID == "" || request.TargetID == "" {
		writeAPIError(w, http.StatusBadRequest, "请选择要合并的两个主题")
		return
	}
	topicMap, err := a.store.MergeTopics(r.PathValue("id"), request.SourceID, request.TargetID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"map": topicMap})
}

func (a *App) handleDeleteLink(w http.ResponseWriter, r *http.Request) {
	topicMap, err := a.store.DeleteLink(
		r.PathValue("id"),
		r.PathValue("topicID"),
		r.PathValue("articleID"),
	)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"map": topicMap})
}

func writeStoreError(w http.ResponseWriter, err error) {
	switch err {
	case errMapNotFound:
		writeAPIError(w, http.StatusNotFound, "主题地图不存在")
	case errTopicNotFound:
		writeAPIError(w, http.StatusNotFound, "主题不存在")
	case errLinkNotFound:
		writeAPIError(w, http.StatusNotFound, "这条资料关联已不存在")
	default:
		writeAPIError(w, http.StatusBadRequest, err.Error())
	}
}
