package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"testing/fstest"

	"mailtopic/internal/store"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	data, err := store.Open(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	assets := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("mail topic")}}
	return httptest.NewServer(New(data, assets))
}

func requestJSON(t *testing.T, method, url string, body any, target any) int {
	t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if target != nil {
		if err := json.NewDecoder(response.Body).Decode(target); err != nil {
			t.Fatal(err)
		}
	}
	return response.StatusCode
}

func TestSuggestionDraftAndCompareFlow(t *testing.T) {
	server := newTestServer(t)
	defer server.Close()

	var bootstrap struct {
		Draft   store.Draft          `json:"draft"`
		History []store.HistoryEntry `json:"history"`
	}
	if status := requestJSON(t, http.MethodGet, server.URL+"/api/bootstrap", nil, &bootstrap); status != http.StatusOK {
		t.Fatalf("bootstrap status: %d", status)
	}

	var suggestions struct {
		Candidates []struct {
			Subject     string `json:"subject"`
			MergedCount int    `json:"mergedCount"`
		} `json:"candidates"`
		Filtered []struct {
			Reason string `json:"reason"`
		} `json:"filtered"`
	}
	status := requestJSON(t, http.MethodPost, server.URL+"/api/suggest", map[string]any{
		"body": bootstrap.Draft.Body,
		"to":   bootstrap.Draft.To,
		"cc":   bootstrap.Draft.Cc,
	}, &suggestions)
	if status != http.StatusOK || len(suggestions.Candidates) == 0 {
		t.Fatalf("suggest status=%d candidates=%d", status, len(suggestions.Candidates))
	}
	if len(suggestions.Filtered) == 0 {
		t.Fatal("expected seeded recipient conflict")
	}

	var saved struct {
		Draft store.Draft `json:"draft"`
	}
	status = requestJSON(t, http.MethodPut, server.URL+"/api/draft", map[string]any{
		"to":      bootstrap.Draft.To,
		"cc":      bootstrap.Draft.Cc,
		"body":    bootstrap.Draft.Body,
		"subject": suggestions.Candidates[0].Subject,
	}, &saved)
	if status != http.StatusOK || saved.Draft.SubjectStale {
		t.Fatalf("expected synced draft, status=%d stale=%v", status, saved.Draft.SubjectStale)
	}
	status = requestJSON(t, http.MethodPut, server.URL+"/api/draft", map[string]any{
		"to":      bootstrap.Draft.To,
		"cc":      bootstrap.Draft.Cc,
		"body":    bootstrap.Draft.Body + " 补充说明。",
		"subject": suggestions.Candidates[0].Subject,
	}, &saved)
	if status != http.StatusOK || !saved.Draft.SubjectStale {
		t.Fatalf("expected stale draft, status=%d stale=%v", status, saved.Draft.SubjectStale)
	}

	var compared struct {
		Shared []string `json:"shared"`
		Items  []any    `json:"items"`
	}
	status = requestJSON(t, http.MethodPost, server.URL+"/api/history/compare", map[string]any{
		"ids": []string{"h-0001", "h-0002"},
	}, &compared)
	if status != http.StatusOK || len(compared.Items) != 2 || len(compared.Shared) == 0 {
		t.Fatalf("compare status=%d items=%d shared=%v", status, len(compared.Items), compared.Shared)
	}
}

func TestSearchAndValidation(t *testing.T) {
	server := newTestServer(t)
	defer server.Close()

	var history struct {
		Total int `json:"total"`
	}
	status := requestJSON(t, http.MethodGet, server.URL+"/api/history?q=%E6%9D%8E%E5%A8%9C", nil, &history)
	if status != http.StatusOK || history.Total == 0 {
		t.Fatalf("search status=%d total=%d", status, history.Total)
	}

	status = requestJSON(t, http.MethodPost, server.URL+"/api/history/compare", map[string]any{
		"ids": []string{"h-0001"},
	}, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("expected compare validation error, got %d", status)
	}

	status = requestJSON(t, http.MethodPost, server.URL+"/api/suggest", map[string]any{
		"body": " ",
	}, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("expected empty body validation error, got %d", status)
	}
}
