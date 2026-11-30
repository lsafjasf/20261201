package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"notemerger/internal/domain"
	"notemerger/internal/store"
)

func TestHTTPEndToEnd(t *testing.T) {
	st := store.New(filepath.Join(t.TempDir(), "db.json"))
	if err := st.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/", http.StripPrefix("/api", New(st).Handler()))

	notes := st.ListNotes()
	original := map[string]string{}
	for _, n := range notes {
		original[n.ID] = n.Content
	}

	ids := []string{notes[0].ID, notes[1].ID, notes[2].ID}
	createBody, _ := json.Marshal(map[string][]string{"noteIds": ids})
	rec := postJSON(t, mux, "/api/merges", createBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("创建合并稿状态码 = %d body=%s", rec.Code, rec.Body.String())
	}
	var merge domain.Merge
	decode(t, rec, &merge)
	if merge.CurrentVersion != 1 {
		t.Fatalf("初始版本 = %d, 期望 1", merge.CurrentVersion)
	}

	theme := merge.Themes[0]
	para := theme.Paragraphs[0]

	acceptBody, _ := json.Marshal(map[string]any{
		"themeId": theme.ID, "accepted": true,
	})
	rec = postJSON(t, mux,
		"/api/merges/"+merge.ID+"/paragraphs/"+para.ID+"/accept", acceptBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("接受段落失败: %s", rec.Body.String())
	}

	editBody, _ := json.Marshal(map[string]string{
		"themeId": theme.ID, "text": "经过人工整理的段落",
	})
	rec = postJSON(t, mux,
		"/api/merges/"+merge.ID+"/paragraphs/"+para.ID+"/edit", editBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("编辑段落失败: %s", rec.Body.String())
	}

	rec = postJSON(t, mux, "/api/merges/"+merge.ID+"/versions",
		mustJSON(map[string]string{"label": "评审版本"}))
	if rec.Code != http.StatusOK {
		t.Fatalf("保存版本失败: %s", rec.Body.String())
	}

	rec = postJSON(t, mux, "/api/merges/"+merge.ID+"/finalize",
		mustJSON(map[string]string{}))
	if rec.Code != http.StatusOK {
		t.Fatalf("定稿失败: %s", rec.Body.String())
	}

	rec = get(mux, "/api/merges/"+merge.ID)
	decode(t, rec, &merge)
	if merge.Status != domain.StatusFinalized {
		t.Fatalf("定稿后状态异常: %s v%d", merge.Status, merge.CurrentVersion)
	}
	if merge.CurrentVersion != 3 || len(merge.Versions) != 3 {
		t.Fatalf("版本异常: current=%d count=%d, 期望均为 3",
			merge.CurrentVersion, len(merge.Versions))
	}

	for id, content := range original {
		note, err := st.GetNote(id)
		if err != nil {
			t.Fatalf("读取原笔记: %v", err)
		}
		if note.Content != content {
			t.Fatalf("原笔记 %s 被修改", id)
		}
	}
}

func TestRejectSingleNote(t *testing.T) {
	st := store.New(filepath.Join(t.TempDir(), "db.json"))
	_ = st.Load()
	mux := http.NewServeMux()
	mux.Handle("/api/", http.StripPrefix("/api", New(st).Handler()))

	body, _ := json.Marshal(map[string][]string{
		"noteIds": {st.ListNotes()[0].ID},
	})
	rec := postJSON(t, mux, "/api/merges", body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("单篇笔记应被拒绝，状态码 = %d", rec.Code)
	}
}

func postJSON(t *testing.T, h http.Handler, path string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("解析响应失败: %v body=%s", err, rec.Body.String())
	}
}

func mustJSON(v any) []byte {
	data, _ := json.Marshal(v)
	return data
}
