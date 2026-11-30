package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func testArticles(t *testing.T) []Article {
	t.Helper()
	articles, err := loadArticles()
	if err != nil {
		t.Fatalf("loadArticles() error = %v", err)
	}
	return articles
}

func TestGenerateMapCoversEveryArticle(t *testing.T) {
	articles := testArticles(t)[:10]
	generated := GenerateMap(articles, "测试主题图")

	if generated.ID == "" || generated.Title != "测试主题图" {
		t.Fatalf("unexpected generated map: %#v", generated)
	}
	if len(generated.Topics) < 2 || len(generated.Topics) > 4 {
		t.Fatalf("topic count = %d, want between 2 and 4", len(generated.Topics))
	}
	covered := make(map[string]bool)
	for _, topic := range generated.Topics {
		if topic.Title == "" || topic.Summary == "" {
			t.Fatalf("topic is missing title or summary: %#v", topic)
		}
		if topic.Position.X < 0 || topic.Position.Y < 0 ||
			topic.Position.X+202 > 900 || topic.Position.Y+116 > 650 {
			t.Fatalf("topic position outside canvas: %#v", topic.Position)
		}
		for _, link := range topic.Links {
			if link.ArticleID == "" || link.Rationale == "" {
				t.Fatalf("incomplete topic link: %#v", link)
			}
			covered[link.ArticleID] = true
		}
	}
	for _, article := range articles {
		if !covered[article.ID] {
			t.Errorf("article %s is not connected to a topic", article.ID)
		}
		if _, ok := generated.ArticlePositions[article.ID]; !ok {
			t.Errorf("article %s has no canvas position", article.ID)
		}
	}
}

func TestStorePersistsLayoutMergeAndDelete(t *testing.T) {
	articles := testArticles(t)[:10]
	path := filepath.Join(t.TempDir(), "maps.json")
	store, err := NewMapStore(path, articles)
	if err != nil {
		t.Fatalf("NewMapStore() error = %v", err)
	}
	generated, err := store.CreateFromArticles(articles, "持久化测试")
	if err != nil {
		t.Fatalf("CreateFromArticles() error = %v", err)
	}
	if len(generated.Topics) < 2 {
		t.Fatal("not enough topics for merge test")
	}

	firstTopic := generated.Topics[0]
	secondTopic := generated.Topics[1]
	expectedMergedLinks := len(firstTopic.Links) + len(secondTopic.Links)
	overlap := 0
	for _, left := range firstTopic.Links {
		for _, right := range secondTopic.Links {
			if left.ArticleID == right.ArticleID {
				overlap++
			}
		}
	}
	expectedMergedLinks -= overlap

	updated, err := store.UpdateLayout(generated.ID, LayoutUpdate{
		Topics:   []NodePosition{{ID: firstTopic.ID, X: 123, Y: 88}},
		Articles: []NodePosition{{ID: articles[0].ID, X: 77, Y: 420}},
	})
	if err != nil {
		t.Fatalf("UpdateLayout() error = %v", err)
	}
	if updated.Topics[0].Position.X != 123 || updated.ArticlePositions[articles[0].ID].Y != 420 {
		t.Fatalf("layout was not updated: %#v", updated)
	}

	merged, err := store.MergeTopics(generated.ID, firstTopic.ID, secondTopic.ID)
	if err != nil {
		t.Fatalf("MergeTopics() error = %v", err)
	}
	if len(merged.Topics) != len(generated.Topics)-1 {
		t.Fatalf("topic count after merge = %d", len(merged.Topics))
	}
	var target *Topic
	for index := range merged.Topics {
		if merged.Topics[index].ID == secondTopic.ID {
			target = &merged.Topics[index]
		}
	}
	if target == nil {
		t.Fatal("merge target not found")
	}
	if len(target.Links) != expectedMergedLinks {
		t.Fatalf("merged link count = %d, want %d", len(target.Links), expectedMergedLinks)
	}

	articleToDelete := target.Links[0].ArticleID
	afterDelete, err := store.DeleteLink(generated.ID, target.ID, articleToDelete)
	if err != nil {
		t.Fatalf("DeleteLink() error = %v", err)
	}
	for _, topic := range afterDelete.Topics {
		if topic.ID != target.ID {
			continue
		}
		if len(topic.Links) != expectedMergedLinks-1 {
			t.Fatalf("link count after delete = %d", len(topic.Links))
		}
		for _, link := range topic.Links {
			if link.ArticleID == articleToDelete {
				t.Fatalf("deleted article %s is still linked", articleToDelete)
			}
		}
	}

	reloaded, err := NewMapStore(path, articles)
	if err != nil {
		t.Fatalf("reload map store: %v", err)
	}
	persisted, err := reloaded.Get(generated.ID)
	if err != nil {
		t.Fatalf("Get() after reload error = %v", err)
	}
	if len(persisted.Topics) != len(merged.Topics) {
		t.Fatalf("persisted topic count = %d", len(persisted.Topics))
	}
}

func TestHTTPWorkflow(t *testing.T) {
	articles := testArticles(t)
	store, err := NewMapStore(filepath.Join(t.TempDir(), "maps.json"), articles)
	if err != nil {
		t.Fatal(err)
	}
	demo := GenerateMap(articles[:10], "演示地图")
	if err := store.Add(demo); err != nil {
		t.Fatal(err)
	}
	app := &App{store: store, articles: articles}
	server := httptest.NewServer(app.routes())
	defer server.Close()

	response := request(t, server.Client(), http.MethodGet, server.URL+"/api/articles", nil)
	if response.status != http.StatusOK {
		t.Fatalf("GET /api/articles status = %d", response.status)
	}

	response = request(t, server.Client(), http.MethodGet, server.URL+"/", nil)
	if response.status != http.StatusOK || !bytes.Contains(response.body, []byte("主题地图")) {
		t.Fatalf("GET / index response invalid: %d", response.status)
	}

	body := bytes.NewBufferString(`{"articleIds":["a01","a04","a05","a07"],"title":"HTTP 新地图"}`)
	response = request(t, server.Client(), http.MethodPost, server.URL+"/api/maps/generate", body)
	if response.status != http.StatusCreated {
		t.Fatalf("POST generate status = %d, body = %s", response.status, response.body)
	}
	var generatedPayload struct {
		Map TopicMap `json:"map"`
	}
	decodeResponse(t, response.body, &generatedPayload)
	generated := generatedPayload.Map
	if generated.Title != "HTTP 新地图" || len(generated.Topics) == 0 {
		t.Fatalf("unexpected generated map: %#v", generated)
	}

	layoutBody := bytes.NewBufferString(`{"topics":[{"id":"` + generated.Topics[0].ID + `","x":42,"y":64}],"articles":[]}`)
	response = request(t, server.Client(), http.MethodPut, server.URL+"/api/maps/"+generated.ID+"/layout", layoutBody)
	if response.status != http.StatusOK {
		t.Fatalf("PUT layout status = %d, body = %s", response.status, response.body)
	}
	decodeResponse(t, response.body, &generatedPayload)
	if generatedPayload.Map.Topics[0].Position.X != 42 {
		t.Fatalf("layout x = %v", generatedPayload.Map.Topics[0].Position.X)
	}

	if len(generated.Topics) > 1 && len(generated.Topics[0].Links) > 0 {
		mergeBody := bytes.NewBufferString(`{"sourceId":"` + generated.Topics[0].ID + `","targetId":"` + generated.Topics[1].ID + `"}`)
		response = request(t, server.Client(), http.MethodPost, server.URL+"/api/maps/"+generated.ID+"/merge", mergeBody)
		if response.status != http.StatusOK {
			t.Fatalf("POST merge status = %d, body = %s", response.status, response.body)
		}
		decodeResponse(t, response.body, &generatedPayload)
		if len(generatedPayload.Map.Topics) != len(generated.Topics)-1 {
			t.Fatalf("topic count after HTTP merge = %d", len(generatedPayload.Map.Topics))
		}

		topicID := generated.Topics[1].ID
		articleID := generated.Topics[1].Links[0].ArticleID
		deleteURL := server.URL + "/api/maps/" + generated.ID + "/topics/" + topicID + "/links/" + articleID
		response = request(t, server.Client(), http.MethodDelete, deleteURL, nil)
		if response.status != http.StatusOK {
			t.Fatalf("DELETE link status = %d, body = %s", response.status, response.body)
		}
	}
}

type testResponse struct {
	status int
	body   []byte
}

func request(t *testing.T, client *http.Client, method, url string, body io.Reader) testResponse {
	t.Helper()
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return testResponse{status: response.StatusCode, body: data}
}

func decodeResponse(t *testing.T, body []byte, target any) {
	t.Helper()
	if err := json.Unmarshal(body, target); err != nil {
		t.Fatalf("decode response: %v\n%s", err, body)
	}
}
