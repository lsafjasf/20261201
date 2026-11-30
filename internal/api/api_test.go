package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"summaryapp/internal/model"
	"summaryapp/internal/store"
)

func newTestServer(t *testing.T) (*httptest.Server, *Service) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "db.json")
	title, body := store.SeedArticle()
	seed := model.Article{
		ID:        "art-test",
		Title:     title,
		Body:      body,
		Summaries: map[model.SummaryLen]*model.Summary{},
	}
	st, err := store.Open(path, seed)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(st)
	if err := service.EnsureSummaries(); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(NewHandler(service, st).Routes())
	t.Cleanup(server.Close)
	return server, service
}

func getArticle(t *testing.T, base string) model.Article {
	t.Helper()
	resp, err := http.Get(base + "/api/article")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var article model.Article
	if err := json.NewDecoder(resp.Body).Decode(&article); err != nil {
		t.Fatal(err)
	}
	return article
}

func requestJSON(t *testing.T, method, url string, payload any) model.Article {
	t.Helper()
	data, _ := json.Marshal(payload)
	req, err := http.NewRequest(method, url, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("状态码 = %d", resp.StatusCode)
	}
	var article model.Article
	if err := json.NewDecoder(resp.Body).Decode(&article); err != nil {
		t.Fatal(err)
	}
	return article
}

func postJSON(t *testing.T, url string, payload any) model.Article {
	return requestJSON(t, http.MethodPost, url, payload)
}

// 锁定的版本在正文更新后保持内容并标记过期；未锁定版本被重算并带差异。
func TestBodyUpdateRespectsLocks(t *testing.T) {
	server, _ := newTestServer(t)
	before := getArticle(t, server.URL)
	lockedBefore := before.Summaries[model.LenShort].Content

	postJSON(t, server.URL+"/api/summaries/short/lock", map[string]bool{"locked": true})

	updated := requestJSON(t, http.MethodPut, server.URL+"/api/article/body", map[string]string{
		"title": "新标题",
		"body":  "完全不同的新来源内容，包含数字 42。[1]\n第二句来源信息用于重算摘要。[2]",
	})

	locked := updated.Summaries[model.LenShort]
	if !locked.Locked || !locked.Stale {
		t.Fatalf("锁定版本应保持锁定并标记过期: %+v", locked)
	}
	if locked.Content != lockedBefore {
		t.Fatal("锁定版本内容不得被重算覆盖")
	}

	for _, length := range []model.SummaryLen{model.LenStandard, model.LenBullets} {
		summary := updated.Summaries[length]
		if summary.Locked || summary.Stale {
			t.Fatalf("%s 不应被锁定或过期", length)
		}
		if summary.LastDiff == nil || !summary.LastDiff.Changed {
			t.Fatalf("%s 应记录与旧版本的差异", length)
		}
		if summary.Fact.CheckedAt == "" || summary.Coverage.CheckedAt == "" {
			t.Fatalf("%s 重算后必须带双重检查结果", length)
		}
	}
}

// 非法长度参数返回 400，而不是 500。
func TestInvalidLengthRejected(t *testing.T) {
	server, _ := newTestServer(t)
	resp, err := http.Post(server.URL+"/api/summaries/unknown/lock",
		"application/json", bytes.NewReader([]byte(`{"locked":true}`)))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("状态码 = %d，期望 400", resp.StatusCode)
	}
}

// 比较接口返回两个版本及相互差异。
func TestCompareEndpoint(t *testing.T) {
	server, _ := newTestServer(t)
	resp, err := http.Get(server.URL + "/api/compare?left=short&right=bullets")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var view CompareView
	if err := json.NewDecoder(resp.Body).Decode(&view); err != nil {
		t.Fatal(err)
	}
	if view.LeftLength != model.LenShort || view.RightLength != model.LenBullets {
		t.Fatalf("比较参数错误: %+v", view)
	}
}
