package web

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"docsearch/internal/mockllm"
	"docsearch/internal/store"
)

type harness struct {
	app *App
	srv *httptest.Server
	doc string
}

func setup(t *testing.T) *harness {
	t.Helper()
	docRoot := t.TempDir()
	dataDir := t.TempDir()
	st, err := store.New(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	app := NewApp(st, mockllm.MockModel)
	router, err := app.Router()
	if err != nil {
		t.Fatal(err)
	}
	return &harness{
		app: app,
		srv: httptest.NewServer(router),
		doc: docRoot,
	}
}

func (h *harness) close() { h.srv.Close() }

func (h *harness) request(t *testing.T, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	var reqBody io.Reader
	if reader != nil {
		reqBody = reader
	}
	req, _ := http.NewRequest(method, h.srv.URL+path, reqBody)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var decoded map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&decoded)
	return resp.StatusCode, decoded
}

func waitPhase(t *testing.T, h *harness) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		status, data := h.request(t, http.MethodGet, "/api/index/progress", nil)
		if status == 200 && data["running"] == false {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("索引构建超时")
}

func TestEndToEndFlow(t *testing.T) {
	h := setup(t)
	defer h.close()

	// 1. 配置资料目录
	status, data := h.request(t, http.MethodPut, "/api/config", map[string]string{
		"doc_dir":   h.doc,
		"model_url": "http://127.0.0.1:1",
		"model":     mockllm.MockModel,
	})
	if status != http.StatusOK || data["message"] != "配置已保存" {
		t.Fatalf("配置保存失败: %d %v", status, data)
	}

	// 2. 放置文档并建立索引
	if err := os.MkdirAll(filepath.Join(h.doc, "guide"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := "数据库连接池通过 maxOpenConns 控制最大连接数。\n配置后需要重启服务生效。\n\n缓存策略采用 LRU 淘汰。\n"
	if err := os.WriteFile(filepath.Join(h.doc, "guide", "db.md"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	status, data = h.request(t, http.MethodPost, "/api/index/build", nil)
	if status != http.StatusAccepted {
		t.Fatalf("触发构建失败: %d %v", status, data)
	}
	waitPhase(t, h)

	// 3. 自然语言检索（模型地址故意不可达，验证本地降级）
	status, data = h.request(t, http.MethodGet,
		"/api/search?q="+url.QueryEscape("如何配置数据库连接池"), nil)
	if status != http.StatusOK {
		t.Fatalf("检索失败: %d %v", status, data)
	}
	if data["count"].(float64) == 0 {
		t.Fatal("应命中段落")
	}
	if data["warning"] == "" {
		t.Fatal("模型不可达时应返回降级提示")
	}
	results := data["results"].([]any)
	top := results[0].(map[string]any)
	if top["rel_path"] != "guide/db.md" {
		t.Fatalf("首条结果路径错误: %v", top["rel_path"])
	}

	// 4. 打开文件（路径穿越攻击应被拒绝）
	status, data = h.request(t, http.MethodGet, "/api/file?path="+url.QueryEscape("guide/db.md"), nil)
	if status != http.StatusOK || data["content"] == "" {
		t.Fatalf("打开文件失败: %d %v", status, data)
	}
	status, _ = h.request(t, http.MethodGet, "/api/file?path="+url.QueryEscape("../../etc/passwd"), nil)
	if status != http.StatusForbidden {
		t.Fatalf("路径穿越应被拒绝，实际状态 %d", status)
	}

	// 5. 保存检索结果
	saveBody := map[string]any{
		"query":    "如何配置数据库连接池",
		"keywords": data["keywords"],
		"results":  []any{top},
	}
	status, data = h.request(t, http.MethodPost, "/api/searches", saveBody)
	if status != http.StatusCreated || data["message"] != "检索结果已保存" {
		t.Fatalf("保存失败: %d %v", status, data)
	}
	status, data = h.request(t, http.MethodGet, "/api/searches", nil)
	if status != http.StatusOK || len(data["items"].([]any)) != 1 {
		t.Fatalf("保存列表错误: %d %v", status, data)
	}

	// 6. 文件变更后索引过期
	time.Sleep(15 * time.Millisecond)
	if err := os.WriteFile(filepath.Join(h.doc, "guide", "db.md"),
		[]byte(content+"新增的连接超时说明。\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	status, data = h.request(t, http.MethodGet, "/api/index/stale", nil)
	if status != http.StatusOK {
		t.Fatalf("过期检测失败: %d", status)
	}
	report := data["report"].(map[string]any)
	if report["stale"] != true || len(report["changed"].([]any)) != 1 {
		t.Fatalf("应报告索引过期: %v", report)
	}
}

func TestConfigRejectsMissingDir(t *testing.T) {
	h := setup(t)
	defer h.close()
	status, data := h.request(t, http.MethodPut, "/api/config", map[string]string{
		"doc_dir": filepath.Join(t.TempDir(), "not-exist"),
	})
	if status != http.StatusBadRequest || data["error"] == "" {
		t.Fatalf("不存在目录应被拒绝: %d %v", status, data)
	}
}
