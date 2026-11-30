package model

import (
	"encoding/json"
	"net/http"
)

// ChatMessage is one message in an OpenAI-style chat request.
type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatRequest is the subset of the chat completions API we accept.
type ChatRequest struct {
	Model    string        `json:"model"`
	Messages []ChatMessage `json:"messages"`
}

// ChatResponse is the subset of the chat completions API we emit.
type ChatResponse struct {
	Model   string       `json:"model"`
	Choices []ChatChoice `json:"choices"`
	Usage   ChatUsage    `json:"usage"`
}

type ChatChoice struct {
	Index        int         `json:"index"`
	Message      ChatMessage `json:"message"`
	FinishReason string      `json:"finish_reason"`
}

type ChatUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// MockHTTPHandler exposes the mock model behind an OpenAI-style endpoint.
func MockHTTPHandler(client Client) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var chatReq ChatRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&chatReq); err != nil {
			http.Error(w, "invalid request: "+err.Error(), http.StatusBadRequest)
			return
		}
		if len(chatReq.Messages) == 0 {
			http.Error(w, "messages required", http.StatusBadRequest)
			return
		}

		var req Request
		if err := json.Unmarshal([]byte(chatReq.Messages[len(chatReq.Messages)-1].Content), &req); err != nil {
			http.Error(w, "invalid model payload: "+err.Error(), http.StatusBadRequest)
			return
		}
		summaries, err := client.Summarize(r.Context(), req)
		if err != nil {
			http.Error(w, "summarize failed: "+err.Error(), http.StatusInternalServerError)
			return
		}
		payload, err := json.Marshal(summaries)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(ChatResponse{
			Model: MockName,
			Choices: []ChatChoice{{
				Index:        0,
				Message:      ChatMessage{Role: "assistant", Content: string(payload)},
				FinishReason: "stop",
			}},
			Usage: ChatUsage{
				PromptTokens:     len(chatReq.Messages[len(chatReq.Messages)-1].Content),
				CompletionTokens: len(payload),
				TotalTokens:      len(chatReq.Messages[len(chatReq.Messages)-1].Content) + len(payload),
			},
		})
	})
	return mux
}
