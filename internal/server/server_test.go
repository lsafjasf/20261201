package server

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"docdiff/internal/model"
	"docdiff/internal/notes"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	store, err := notes.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mux, err := NewMux(Deps{Model: model.NewMock(), Notes: store})
	if err != nil {
		t.Fatal(err)
	}
	return mux
}

func uploadCompare(t *testing.T, handler http.Handler, oldDoc, newDoc string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	writePart := func(field, name, content string) {
		part, err := writer.CreateFormFile(field, name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	writePart("old", "old.md", oldDoc)
	writePart("new", "new.md", newDoc)
	writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/compare", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestCompareAndSummarizeFlow(t *testing.T) {
	handler := newTestServer(t)
	rec := uploadCompare(t, handler,
		"# 标题\n\n保留内容\n\n旧的功能说明文字",
		"# 标题\n\n保留内容\n\n新的功能说明文字\n\n新增段落")
	if rec.Code != http.StatusOK {
		t.Fatalf("compare failed: %d %s", rec.Code, rec.Body.String())
	}

	var compare struct {
		Rows []struct {
			ID   int    `json:"id"`
			Type string `json:"type"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &compare); err != nil {
		t.Fatal(err)
	}
	if len(compare.Rows) < 3 {
		t.Fatalf("expected aligned rows, got %+v", compare.Rows)
	}

	changes := make([]map[string]any, 0)
	for _, row := range compare.Rows {
		if row.Type != "unchanged" {
			changes = append(changes, map[string]any{"rowId": row.ID, "type": row.Type})
		}
	}
	sumBody, _ := json.Marshal(map[string]any{"oldName": "old.md", "newName": "new.md", "changes": changes})
	sumReq := httptest.NewRequest(http.MethodPost, "/api/summarize", bytes.NewReader(sumBody))
	sumReq.Header.Set("Content-Type", "application/json")
	sumRec := httptest.NewRecorder()
	handler.ServeHTTP(sumRec, sumReq)
	if sumRec.Code != http.StatusOK {
		t.Fatalf("summarize failed: %d %s", sumRec.Code, sumRec.Body.String())
	}
	var sumResp struct {
		Model     string `json:"model"`
		Summaries []struct {
			RowID int    `json:"rowId"`
			Title string `json:"title"`
		} `json:"summaries"`
	}
	if err := json.Unmarshal(sumRec.Body.Bytes(), &sumResp); err != nil {
		t.Fatal(err)
	}
	if len(sumResp.Summaries) != len(changes) || sumResp.Model != model.MockName {
		t.Fatalf("unexpected summaries: %+v", sumResp)
	}
}

func TestNoteCRUD(t *testing.T) {
	handler := newTestServer(t)

	noteBody := `{"sessionId":"s1","rowId":3,"type":"modified","title":"语义修改","content":"请确认措辞","oldName":"a.md","newName":"b.md"}`
	createReq := httptest.NewRequest(http.MethodPost, "/api/notes", strings.NewReader(noteBody))
	createReq.Header.Set("Content-Type", "application/json")
	createRec := httptest.NewRecorder()
	handler.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create note failed: %d %s", createRec.Code, createRec.Body.String())
	}
	var created notes.Note
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/notes?sessionId=s1", nil)
	listRec := httptest.NewRecorder()
	handler.ServeHTTP(listRec, listReq)
	if !strings.Contains(listRec.Body.String(), created.ID) {
		t.Fatalf("list should contain created note: %s", listRec.Body.String())
	}

	deleteReq := httptest.NewRequest(http.MethodDelete, "/api/notes/"+created.ID, nil)
	deleteRec := httptest.NewRecorder()
	handler.ServeHTTP(deleteRec, deleteReq)
	if deleteRec.Code != http.StatusNoContent {
		t.Fatalf("delete failed: %d", deleteRec.Code)
	}

	listRec2 := httptest.NewRecorder()
	handler.ServeHTTP(listRec2, httptest.NewRequest(http.MethodGet, "/api/notes?sessionId=s1", nil))
	if strings.Contains(listRec2.Body.String(), created.ID) {
		t.Fatal("note should be gone after delete")
	}
}

func TestCompareRejectsMissingFile(t *testing.T) {
	handler := newTestServer(t)
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, _ := writer.CreateFormFile("old", "old.md")
	part.Write([]byte("# old"))
	writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/compare", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestStaticAssetsServed(t *testing.T) {
	handler := newTestServer(t)

	indexRec := httptest.NewRecorder()
	handler.ServeHTTP(indexRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if indexRec.Code != http.StatusOK || !strings.Contains(indexRec.Body.String(), "Markdown 文档版本对比") {
		t.Fatalf("index page not served: %d", indexRec.Code)
	}

	jsRec := httptest.NewRecorder()
	handler.ServeHTTP(jsRec, httptest.NewRequest(http.MethodGet, "/static/app.js", nil))
	if jsRec.Code != http.StatusOK || !strings.Contains(jsRec.Body.String(), "generateSummaries") {
		t.Fatalf("javascript asset not served: %d", jsRec.Code)
	}

	notFoundRec := httptest.NewRecorder()
	handler.ServeHTTP(notFoundRec, httptest.NewRequest(http.MethodGet, "/unknown", nil))
	if notFoundRec.Code != http.StatusNotFound {
		t.Fatalf("unknown path should be 404, got %d", notFoundRec.Code)
	}
}
