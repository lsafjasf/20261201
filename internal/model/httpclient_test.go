package model

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPClientRejectsNonLoopback(t *testing.T) {
	if _, err := NewHTTPClient("https://api.example.com/v1", MockName); err == nil {
		t.Fatal("expected non-loopback endpoint to be rejected")
	}
	if _, err := NewHTTPClient("http://8.8.8.8:8080", MockName); err == nil {
		t.Fatal("expected public IP endpoint to be rejected")
	}
}

func TestHTTPClientCallsLocalMockEndpoint(t *testing.T) {
	server := httptest.NewServer(MockHTTPHandler(NewMock()))
	defer server.Close()

	client, err := NewHTTPClient(server.URL, MockName)
	if err != nil {
		t.Fatalf("loopback endpoint should be allowed: %v", err)
	}
	summaries, err := client.Summarize(context.Background(), Request{
		Changes: []Change{{RowID: 7, Type: Added, NewPreview: "本地接口生成"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(summaries) != 1 || summaries[0].RowID != 7 {
		t.Fatalf("unexpected summaries: %+v", summaries)
	}
}

func TestMockHTTPHandlerRejectsBadPayload(t *testing.T) {
	server := httptest.NewServer(MockHTTPHandler(NewMock()))
	defer server.Close()

	resp, err := http.Post(server.URL+"/v1/chat/completions", "application/json", bytes.NewBufferString("{bad"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for malformed JSON, got %d", resp.StatusCode)
	}
}

func TestMockHTTPHandlerRoundTrip(t *testing.T) {
	server := httptest.NewServer(MockHTTPHandler(NewMock()))
	defer server.Close()

	reqBody, _ := json.Marshal(ChatRequest{
		Model: MockName,
		Messages: []ChatMessage{{
			Role:    "user",
			Content: `{"changes":[{"rowId":1,"type":"removed","oldPreview":"旧"}]}`,
		}},
	})
	resp, err := http.Post(server.URL+"/v1/chat/completions", "application/json", bytes.NewReader(reqBody))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var chatResp ChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&chatResp); err != nil {
		t.Fatal(err)
	}
	if len(chatResp.Choices) != 1 || !strings.Contains(chatResp.Choices[0].Message.Content, "删除段落") {
		t.Fatalf("unexpected chat response: %+v", chatResp)
	}
}
