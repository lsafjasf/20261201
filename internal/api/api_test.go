package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kbqa/internal/model"
	"kbqa/internal/store"
)

func newTestServer(t *testing.T) (*Server, http.Handler) {
	t.Helper()
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	srv := &Server{
		DB:     db,
		Model:  model.NewEngine(),
		Static: http.NotFoundHandler(),
	}
	return srv, srv.NewRouter()
}

func postJSON(t *testing.T, h http.Handler, path string, body any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response %q: %v", rec.Body.String(), err)
	}
	return rec.Code, out
}

func TestFullAskAndCitationFlow(t *testing.T) {
	_, router := newTestServer(t)

	status, uploadResp := postJSON(t, router, "/api/documents", map[string]string{
		"filename": "handbook.md",
		"content":  "# 员工手册\n\n年假入职满一年有 5 天。\n\n报销需要 10 个工作日内提交发票。\n",
	})
	if status != http.StatusOK {
		t.Fatalf("upload status = %d, body = %v", status, uploadResp)
	}

	status, chatResp := postJSON(t, router, "/api/sessions", map[string]string{
		"question": "年假有几天？",
	})
	if status != http.StatusOK {
		t.Fatalf("create session status = %d", status)
	}
	session := chatResp["session"].(map[string]any)
	messages := session["messages"].([]any)
	if len(messages) != 2 {
		t.Fatalf("expected user + assistant message, got %d", len(messages))
	}
	assistant := messages[1].(map[string]any)
	citations := assistant["citations"].([]any)
	if len(citations) == 0 {
		t.Fatal("expected grounded answer with citations")
	}
	first := citations[0].(map[string]any)
	if first["filename"] != "handbook.md" || first["expired"] == true {
		t.Fatalf("fresh citation expected, got %v", first)
	}
	sessionID := session["id"].(string)

	// Citation offsets must slice the exact source paragraph at that version.
	docReq := httptest.NewRequest(http.MethodGet, "/api/documents/"+first["documentId"].(string), nil)
	docRec := httptest.NewRecorder()
	router.ServeHTTP(docRec, docReq)
	var docResp struct {
		Document struct {
			Content string `json:"content"`
		} `json:"document"`
	}
	if err := json.Unmarshal(docRec.Body.Bytes(), &docResp); err != nil {
		t.Fatalf("decode document: %v", err)
	}
	start := int(first["charStart"].(float64))
	end := int(first["charEnd"].(float64))
	runes := []rune(docResp.Document.Content)
	sliced := string(runes[start:end])
	if !strings.Contains(sliced, "年假") {
		t.Fatalf("citation offsets must land on the cited paragraph, got %q", sliced)
	}

	// Continuous follow-up stays grounded through question rewriting.
	status, followResp := postJSON(t, router, "/api/sessions/"+sessionID+"/messages",
		map[string]string{"question": "还有呢"})
	if status != http.StatusOK {
		t.Fatalf("follow-up status = %d", status)
	}
	followSession := followResp["session"].(map[string]any)
	if len(followSession["messages"].([]any)) != 4 {
		t.Fatal("follow-up turn was not appended")
	}

	// Unsupported upload is rejected.
	status, bad := postJSON(t, router, "/api/documents", map[string]string{
		"filename": "notes.pdf",
		"content":  "x",
	})
	if status != http.StatusBadRequest || !strings.Contains(bad["error"].(string), ".md") {
		t.Fatalf("expected unsupported-file error, got %d %v", status, bad)
	}

	// Re-uploading the same filename bumps the version and expires old citations.
	status, updateResp := postJSON(t, router, "/api/documents", map[string]string{
		"filename": "handbook.md",
		"content":  "# 员工手册\n\n年假调整为入职满一年 10 天。\n",
	})
	if status != http.StatusOK {
		t.Fatalf("re-upload status = %d", status)
	}
	updatedDoc := updateResp["document"].(map[string]any)
	if updatedDoc["version"].(float64) != 2 {
		t.Fatalf("expected version 2, got %v", updatedDoc["version"])
	}

	req := httptest.NewRequest(http.MethodGet, "/api/sessions/"+sessionID, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var refreshed map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &refreshed); err != nil {
		t.Fatalf("decode session: %v", err)
	}
	stored := refreshed["session"].(map[string]any)["messages"].([]any)
	oldAnswer := stored[1].(map[string]any)["citations"].([]any)
	for _, raw := range oldAnswer {
		if raw.(map[string]any)["expired"] != true {
			t.Fatalf("old citation must be marked expired: %v", raw)
		}
	}
}

func TestInsufficientAnswer(t *testing.T) {
	_, router := newTestServer(t)
	postJSON(t, router, "/api/documents", map[string]string{
		"filename": "kb.txt",
		"content":  "年假入职满一年有 5 天。\n",
	})
	status, resp := postJSON(t, router, "/api/sessions", map[string]string{
		"question": "食堂午餐多少钱？",
	})
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	assistant := resp["session"].(map[string]any)["messages"].([]any)[1].(map[string]any)
	if assistant["insufficient"] != true {
		t.Fatalf("expected insufficient flag, got %v", assistant)
	}
	if _, ok := assistant["citations"].([]any); ok {
		t.Fatal("insufficient answer must carry no citations")
	}
}
