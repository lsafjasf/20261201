package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"contentreview/internal/contentreview"
)

func testHandler(t *testing.T) http.Handler {
	t.Helper()
	service, err := contentreview.OpenService(
		filepath.Join("..", "..", "data", "rules.json"),
		filepath.Join(t.TempDir(), "state.json"),
		filepath.Join("..", "..", "data", "articles.json"),
	)
	if err != nil {
		t.Fatalf("OpenService() error = %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(service, filepath.Join("..", "..", "web"), logger)
}

func TestMetaAndArticleEndpoints(t *testing.T) {
	handler := testHandler(t)
	metaRecorder := httptest.NewRecorder()
	handler.ServeHTTP(metaRecorder, httptest.NewRequest(http.MethodGet, "/api/meta", nil))
	if metaRecorder.Code != http.StatusOK {
		t.Fatalf("GET /api/meta status = %d", metaRecorder.Code)
	}
	var meta contentreview.MetaResponse
	if err := json.Unmarshal(metaRecorder.Body.Bytes(), &meta); err != nil {
		t.Fatalf("decode meta: %v", err)
	}
	if meta.Model.Provider != "local-mock" || len(meta.ArticleTypes) != 3 {
		t.Fatalf("unexpected meta: %#v", meta)
	}

	detailRecorder := httptest.NewRecorder()
	handler.ServeHTTP(detailRecorder, httptest.NewRequest(http.MethodGet, "/api/articles/art-news-energy", nil))
	if detailRecorder.Code != http.StatusOK {
		t.Fatalf("GET article status = %d", detailRecorder.Code)
	}
	var detail contentreview.ArticleDetail
	if err := json.Unmarshal(detailRecorder.Body.Bytes(), &detail); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	if detail.RuleVersion.ID != "news-rules-v2" || len(detail.Article.Findings) == 0 {
		t.Fatalf("unexpected detail: %#v", detail)
	}
}

func TestIgnoreRequiresReasonOverHTTP(t *testing.T) {
	handler := testHandler(t)
	missing := httptest.NewRecorder()
	handler.ServeHTTP(missing, jsonRequest(http.MethodPost, "/api/articles/art-news-energy/findings/not-a-real-finding/ignore", map[string]any{"reason": ""}))
	if missing.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty reason status = %d, want %d", missing.Code, http.StatusUnprocessableEntity)
	}

	detail := getDetail(t, handler, "art-news-energy")
	var findingID string
	for _, finding := range detail.Article.Findings {
		if finding.Status == contentreview.FindingOpen {
			findingID = finding.ID
			break
		}
	}
	if findingID == "" {
		t.Fatal("no open finding available")
	}
	ignored := httptest.NewRecorder()
	handler.ServeHTTP(ignored, jsonRequest(
		http.MethodPost,
		"/api/articles/art-news-energy/findings/"+findingID+"/ignore",
		map[string]any{"reason": "已核实，可接受", "actor": "测试审核员"},
	))
	if ignored.Code != http.StatusOK {
		t.Fatalf("ignore status = %d, body=%s", ignored.Code, ignored.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(ignored.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode ignore response: %v", err)
	}
	if _, ok := body["audits"]; !ok {
		t.Fatal("ignore response did not include audit records")
	}

	restored := httptest.NewRecorder()
	handler.ServeHTTP(restored, jsonRequest(
		http.MethodPost,
		"/api/articles/art-news-energy/findings/"+findingID+"/restore",
		map[string]any{"reason": "重新复核"},
	))
	if restored.Code != http.StatusOK {
		t.Fatalf("restore status = %d, body=%s", restored.Code, restored.Body.String())
	}
}

func TestStaticPageServed(t *testing.T) {
	handler := testHandler(t)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET / status = %d", recorder.Code)
	}
	if !bytes.Contains(recorder.Body.Bytes(), []byte("发布检查台")) {
		t.Fatal("static index page content not served")
	}
}

func getDetail(t *testing.T, handler http.Handler, id string) contentreview.ArticleDetail {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/articles/"+id, nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET article status = %d", recorder.Code)
	}
	var detail contentreview.ArticleDetail
	if err := json.Unmarshal(recorder.Body.Bytes(), &detail); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	return detail
}

func jsonRequest(method, path string, body any) *http.Request {
	raw, _ := json.Marshal(body)
	request := httptest.NewRequest(method, path, bytes.NewReader(raw))
	request.Header.Set("Content-Type", "application/json")
	return request
}
