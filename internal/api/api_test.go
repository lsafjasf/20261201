package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"feedbackbench/internal/store"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	st, err := store.New(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	return New(st)
}

func doJSON(t *testing.T, handler http.Handler, method, path string, body any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	var decoded map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
			t.Fatalf("响应不是 JSON: %v, body=%s", err, rec.Body.String())
		}
	}
	return rec, decoded
}

func TestImportAndState(t *testing.T) {
	handler := newTestServer(t)

	rec, body := doJSON(t, handler, http.MethodPost, "/api/feedback/import", map[string]any{
		"feedback": []map[string]string{
			{"content": "登录验证码收不到，登不上", "source": "工单"},
			{"content": "自动续费扣费怎么退款", "source": "评论"},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("import status = %d body=%v", rec.Code, body)
	}
	if body["imported"].(float64) != 2 {
		t.Fatalf("imported = %v", body["imported"])
	}

	rec, state := doJSON(t, handler, http.MethodGet, "/api/state", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("state status = %d", rec.Code)
	}
	if state["total"].(float64) != 2 {
		t.Fatalf("total = %v", state["total"])
	}
	clusters := state["clusters"].([]any)
	if len(clusters) != 2 {
		t.Fatalf("cluster count = %d, want 2", len(clusters))
	}
}

func TestValidationAndNotFound(t *testing.T) {
	handler := newTestServer(t)

	rec, body := doJSON(t, handler, http.MethodPost, "/api/feedback/import", map[string]any{
		"feedback": []any{},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty import status = %d", rec.Code)
	}
	if body["error"] == "" {
		t.Fatal("应返回错误信息")
	}

	rec, _ = doJSON(t, handler, http.MethodPost, "/api/clusters/missing/rename", map[string]any{
		"name": "新名字",
	})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("rename missing status = %d, want 404", rec.Code)
	}
}

func TestMergeFlow(t *testing.T) {
	handler := newTestServer(t)
	doJSON(t, handler, http.MethodPost, "/api/feedback/import", map[string]any{
		"feedback": []map[string]string{
			{"content": "登录验证码收不到"},
			{"content": "支付退款失败"},
			{"content": "又一次登不上账号"},
		},
	})
	_, state := doJSON(t, handler, http.MethodGet, "/api/state", nil)
	clusters := state["clusters"].([]any)
	if len(clusters) != 2 {
		t.Fatalf("cluster count = %d, want 2", len(clusters))
	}

	var loginID, paymentID string
	for _, item := range clusters {
		cluster := item.(map[string]any)
		switch cluster["topicKey"] {
		case "login":
			loginID = cluster["id"].(string)
		case "payment":
			paymentID = cluster["id"].(string)
		}
	}

	rec, body := doJSON(t, handler, http.MethodPost, "/api/clusters/merge", map[string]string{
		"targetId": loginID,
		"sourceId": paymentID,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("merge status = %d body=%v", rec.Code, body)
	}

	_, after := doJSON(t, handler, http.MethodGet, "/api/state", nil)
	if len(after["clusters"].([]any)) != 1 {
		t.Fatal("合并后应只剩一个主题")
	}
}
