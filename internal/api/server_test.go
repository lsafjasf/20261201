package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"sourced-report/internal/report"
	"sourced-report/internal/store"
)

func testServer(t *testing.T) http.Handler {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "reports.json"))
	if err != nil {
		t.Fatal(err)
	}
	return New(st)
}

func callJSON(t *testing.T, handler http.Handler, method, path string, payload any, target any) *httptest.ResponseRecorder {
	t.Helper()
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(data)
	}
	req := httptest.NewRequest(method, path, body)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if target != nil && rec.Code < 300 {
		if err := json.Unmarshal(rec.Body.Bytes(), target); err != nil {
			t.Fatalf("decode response (%d): %v\n%s", rec.Code, err, rec.Body.String())
		}
	}
	return rec
}

func TestReportLifecycleKeepsSourcesConsistent(t *testing.T) {
	handler := testServer(t)
	created := &report.Report{}
	rec := callJSON(t, handler, http.MethodPost, "/api/reports", map[string]any{
		"title": "链路测试",
		"paragraphs": []map[string]string{
			{"id": "p1", "text": "先引用第二个来源 [2]。"},
		},
		"sources": []map[string]any{
			{"number": 1, "title": "来源一", "url": "https://one.example"},
			{"number": 2, "title": "来源二", "url": "https://two.example"},
		},
	}, created)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status %d: %s", rec.Code, rec.Body.String())
	}
	if len(created.Sources) != 1 || created.Sources[0].Number != 1 || created.Sources[0].Title != "来源二" {
		t.Fatalf("create did not normalize: %+v", created.Sources)
	}
	if created.Paragraphs[0].Text != "先引用第二个来源 [1]。" {
		t.Fatalf("body did not normalize: %q", created.Paragraphs[0].Text)
	}

	created.Paragraphs[0].Text = "改写后仍引用 [2]，并加入缺失引用 [9]。"
	created.Sources = []report.Source{
		{ID: "s1", Number: 1, Title: "来源一", URL: "https://one.example"},
		{ID: "s2", Number: 2, Title: "来源二", URL: "https://two.example"},
	}
	updated := &report.Report{}
	rec = callJSON(t, handler, http.MethodPut, "/api/reports/"+created.ID, created, updated)
	if rec.Code != http.StatusOK {
		t.Fatalf("update status %d: %s", rec.Code, rec.Body.String())
	}
	if len(updated.Sources) != 2 {
		t.Fatalf("expected one real and one missing source: %+v", updated.Sources)
	}
	if !updated.Sources[1].Missing || updated.Sources[1].Title != report.MissingTitle {
		t.Fatalf("missing marker not retained: %+v", updated.Sources[1])
	}
	if updated.Paragraphs[0].Text != "改写后仍引用 [1]，并加入缺失引用 [2]。" {
		t.Fatalf("unexpected renumbered body: %q", updated.Paragraphs[0].Text)
	}

	exportReq := httptest.NewRequest(http.MethodGet, "/api/reports/"+updated.ID+"/export", nil)
	exportRec := httptest.NewRecorder()
	handler.ServeHTTP(exportRec, exportReq)
	if exportRec.Code != http.StatusOK {
		t.Fatalf("export status %d: %s", exportRec.Code, exportRec.Body.String())
	}
	if !strings.Contains(exportRec.Body.String(), "⚠️ 缺失来源") {
		t.Fatalf("missing marker absent from export:\n%s", exportRec.Body.String())
	}
	if contentType := exportRec.Header().Get("Content-Type"); !strings.Contains(contentType, "text/markdown") {
		t.Fatalf("unexpected export content type: %s", contentType)
	}
}

func TestMergeExportAndReimport(t *testing.T) {
	handler := testServer(t)
	created := &report.Report{}
	callJSON(t, handler, http.MethodPost, "/api/reports", map[string]any{
		"title": "合并测试",
		"paragraphs": []map[string]string{
			{"id": "p1", "text": "合并引用 [1][2]，并保留 [3]。"},
		},
		"sources": []map[string]any{
			{"id": "s1", "number": 1, "title": "来源一", "url": "https://one.example", "publisher": "出版甲"},
			{"id": "s2", "number": 2, "title": "来源二", "url": "https://two.example", "author": "作者乙"},
			{"id": "s3", "number": 3, "title": "来源三", "url": "https://three.example"},
		},
	}, created)

	merged := &report.Report{}
	rec := callJSON(t, handler, http.MethodPost, "/api/reports/"+created.ID+"/merge", map[string]any{
		"keep": 1, "numbers": []int{1, 2},
	}, merged)
	if rec.Code != http.StatusOK {
		t.Fatalf("merge status %d: %s", rec.Code, rec.Body.String())
	}
	if len(merged.Sources) != 2 {
		t.Fatalf("expected two sources after merge: %+v", merged.Sources)
	}
	if merged.Sources[0].Publisher != "出版甲" || merged.Sources[0].Author != "作者乙" {
		t.Fatalf("merged metadata incomplete: %+v", merged.Sources[0])
	}
	if got := merged.Paragraphs[0].Text; got != "合并引用 [1]，并保留 [2]。" {
		t.Fatalf("unexpected merged body: %q", got)
	}

	exportReq := httptest.NewRequest(http.MethodGet, "/api/reports/"+merged.ID+"/export", nil)
	exportRec := httptest.NewRecorder()
	handler.ServeHTTP(exportRec, exportReq)
	markdown := exportRec.Body.String()

	importReq := httptest.NewRequest(http.MethodPost, "/api/import", strings.NewReader(markdown))
	importReq.Header.Set("Content-Type", "text/markdown")
	importRec := httptest.NewRecorder()
	handler.ServeHTTP(importRec, importReq)
	if importRec.Code != http.StatusCreated {
		t.Fatalf("import status %d: %s", importRec.Code, importRec.Body.String())
	}
	imported := &report.Report{}
	if err := json.Unmarshal(importRec.Body.Bytes(), imported); err != nil {
		t.Fatal(err)
	}
	if imported.Title != merged.Title || imported.Paragraphs[0].Text != merged.Paragraphs[0].Text {
		t.Fatalf("round trip changed report: %+v", imported)
	}
	if len(imported.Sources) != len(merged.Sources) || imported.Sources[0].Author != "作者乙" {
		t.Fatalf("round trip changed sources: %+v", imported.Sources)
	}
}
