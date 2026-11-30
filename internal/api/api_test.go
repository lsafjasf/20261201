package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"policy-diff/internal/model"
	"policy-diff/internal/store"
)

func newTestServer(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	storage, err := store.New(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatalf("创建存储失败: %v", err)
	}
	handler := &Handler{
		Store: storage,
		Model: model.NewClient(""),
	}
	return httptest.NewServer(handler.Mux()), storage
}

func postJSON(t *testing.T, server *httptest.Server, path string, body any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	resp, err := http.Post(server.URL+path, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("请求 %s 失败: %v", path, err)
	}
	defer resp.Body.Close()
	var data map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	return resp.StatusCode, data
}

func TestDocumentAndComparisonFlow(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()

	status, oldResp := postJSON(t, server, "/api/documents", map[string]string{
		"title":   "旧版制度",
		"content": "第一条 保持不变的条款。\n第二条 旧的审批时限是三天。\n第三条 将被删除的条款。",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建旧文档期望 201，实际 %d", status)
	}
	status, newResp := postJSON(t, server, "/api/documents", map[string]string{
		"title":   "新版制度",
		"content": "第一条 保持不变的条款。\n第二条 新的审批时限是一天。\n第四条 新增的远程办公条款。",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建新文档期望 201，实际 %d", status)
	}

	resp, err := http.Get(server.URL + "/api/documents")
	if err != nil {
		t.Fatalf("获取文档列表失败: %v", err)
	}
	var docs []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&docs); err != nil {
		t.Fatalf("解析文档列表失败: %v", err)
	}
	resp.Body.Close()
	if len(docs) != 2 {
		t.Fatalf("期望 2 份文档，实际 %d", len(docs))
	}

	status, cmpResp := postJSON(t, server, "/api/comparisons", map[string]string{
		"oldDocId": oldResp["id"].(string),
		"newDocId": newResp["id"].(string),
	})
	if status != http.StatusCreated {
		t.Fatalf("创建对照期望 201，实际 %d", status)
	}

	stats := cmpResp["stats"].(map[string]any)
	if stats["same"].(float64) != 1 || stats["modified"].(float64) != 1 ||
		stats["deleted"].(float64) != 1 || stats["added"].(float64) != 1 {
		t.Fatalf("对照统计不符合预期: %v", stats)
	}

	groups := cmpResp["groups"].([]any)
	if len(groups) != 3 {
		t.Fatalf("表述变化、删除、新增应分成三个分组，实际 %d", len(groups))
	}
	for _, item := range groups {
		group := item.(map[string]any)
		if group["explanation"] == "" || group["summary"] == "" {
			t.Fatalf("分组缺少 AI 说明: %v", group)
		}
		if group["source"] != "mock" {
			t.Fatalf("本地 mock 模式来源应为 mock，实际 %v", group["source"])
		}
	}
	totalPairs := 0
	for _, item := range groups {
		totalPairs += len(item.(map[string]any)["pairIndex"].([]any))
	}
	if totalPairs != 3 {
		t.Fatalf("两个分组合计应包含 3 条变化条款，实际 %d", totalPairs)
	}

	cmpID := cmpResp["id"].(string)
	getResp, err := http.Get(server.URL + "/api/comparisons/" + cmpID)
	if err != nil {
		t.Fatalf("获取对照详情失败: %v", err)
	}
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("对照详情期望 200，实际 %d", getResp.StatusCode)
	}
	getResp.Body.Close()

	reResp, err := http.Post(server.URL+"/api/comparisons/"+cmpID+"/groups/0/explain", "application/json", nil)
	if err != nil {
		t.Fatalf("重新生成说明失败: %v", err)
	}
	defer reResp.Body.Close()
	if reResp.StatusCode != http.StatusOK {
		t.Fatalf("重新生成说明期望 200，实际 %d", reResp.StatusCode)
	}
	var reGroup map[string]any
	if err := json.NewDecoder(reResp.Body).Decode(&reGroup); err != nil {
		t.Fatalf("解析重新生成结果失败: %v", err)
	}
	if reGroup["explanation"] == "" {
		t.Fatal("重新生成的说明为空")
	}
}

func TestValidationAndNotFound(t *testing.T) {
	server, _ := newTestServer(t)
	defer server.Close()

	status, resp := postJSON(t, server, "/api/documents", map[string]string{
		"title":   "",
		"content": "",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("空文档期望 400，实际 %d", status)
	}
	if resp["error"] == "" {
		t.Fatal("错误响应应包含 error 信息")
	}

	missing, err := http.Get(server.URL + "/api/documents/missing-id")
	if err != nil {
		t.Fatalf("请求缺失文档失败: %v", err)
	}
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("缺失文档期望 404，实际 %d", missing.StatusCode)
	}
	missing.Body.Close()

	status, _ = postJSON(t, server, "/api/comparisons", map[string]string{
		"oldDocId": "doc_x",
		"newDocId": "doc_y",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("不存在文档的对照请求期望 400，实际 %d", status)
	}
}
