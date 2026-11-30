package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestArticleHTTPFlow(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	testServer := httptest.NewServer((&Server{store: store}).Routes())
	defer testServer.Close()

	createBody, _ := json.Marshal(createArticleRequest{Title: "HTTP 测试", Source: testSource})
	response, err := http.Post(testServer.URL+"/api/articles", "application/json", bytes.NewReader(createBody))
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("create returned %d", response.StatusCode)
	}

	var article Article
	if err := json.NewDecoder(response.Body).Decode(&article); err != nil {
		t.Fatalf("decode created article: %v", err)
	}
	if article.ID == "" || len(article.Draft.Outline) == 0 {
		t.Fatal("created article is incomplete")
	}

	article.Draft.Outline[0].Title = "HTTP 修改后的标题"
	updateBody, _ := json.Marshal(updateDraftRequest{
		Title:   "HTTP 测试（修订）",
		Outline: article.Draft.Outline,
		Action:  "title",
		Detail:  "修改一级节点标题",
	})
	updateRequest, _ := http.NewRequest(
		http.MethodPatch,
		testServer.URL+"/api/articles/"+article.ID+"/draft",
		bytes.NewReader(updateBody),
	)
	updateRequest.Header.Set("Content-Type", "application/json")
	updateResponse, err := http.DefaultClient.Do(updateRequest)
	if err != nil {
		t.Fatalf("update request: %v", err)
	}
	defer updateResponse.Body.Close()
	if updateResponse.StatusCode != http.StatusOK {
		t.Fatalf("update returned %d", updateResponse.StatusCode)
	}

	saveBody, _ := json.Marshal(saveVersionRequest{
		Title:   article.Draft.Title,
		Outline: article.Draft.Outline,
		Note:    "HTTP 保存",
	})
	saveResponse, err := http.Post(
		testServer.URL+"/api/articles/"+article.ID+"/versions",
		"application/json",
		bytes.NewReader(saveBody),
	)
	if err != nil {
		t.Fatalf("save request: %v", err)
	}
	defer saveResponse.Body.Close()
	if saveResponse.StatusCode != http.StatusCreated {
		t.Fatalf("save returned %d", saveResponse.StatusCode)
	}
	var saved Article
	if err := json.NewDecoder(saveResponse.Body).Decode(&saved); err != nil {
		t.Fatalf("decode saved article: %v", err)
	}
	if len(saved.Versions) != 2 || saved.Dirty {
		t.Fatalf("unexpected saved version state: %#v", saved)
	}

	staticResponse, err := http.Get(testServer.URL + "/")
	if err != nil {
		t.Fatalf("static request: %v", err)
	}
	defer staticResponse.Body.Close()
	buffer := new(bytes.Buffer)
	_, _ = buffer.ReadFrom(staticResponse.Body)
	if !strings.Contains(buffer.String(), "长文提纲工作台") {
		t.Fatal("index page was not served")
	}
}
