// Package mockllm provides an OpenAI-compatible local model endpoint plus a
// client. The mock performs deterministic keyword extraction so the whole
// pipeline works without any external service.
package mockllm

import (
	"encoding/json"
	"net/http"
	"time"

	"docsearch/internal/tokenize"
)

const MockModel = "mock-keyword-extractor"

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	ID      string         `json:"id"`
	Object  string         `json:"object"`
	Created int64          `json:"created"`
	Model   string         `json:"model"`
	Choices []chatChoice   `json:"choices"`
	Usage   map[string]int `json:"usage"`
}

type chatChoice struct {
	Index        int         `json:"index"`
	Message      chatMessage `json:"message"`
	FinishReason string      `json:"finish_reason"`
}

// ExtractKeywords mimics an NLU model: pull meaningful tokens from the last
// user message and return them as JSON the search layer understands.
func ExtractKeywords(query string) []string {
	toks := tokenize.Tokens(query)
	var long, short []string
	for _, t := range toks {
		if len([]rune(t)) >= 2 {
			long = append(long, t)
		} else {
			short = append(short, t)
		}
	}
	out := append(long, short...)
	if len(out) > 8 {
		out = out[:8]
	}
	return out
}

// Handler exposes POST /v1/chat/completions.
func Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req chatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		query := ""
		for i := len(req.Messages) - 1; i >= 0; i-- {
			if req.Messages[i].Role == "user" {
				query = req.Messages[i].Content
				break
			}
		}
		payload, _ := json.Marshal(map[string][]string{"keywords": ExtractKeywords(query)})
		keywords := ExtractKeywords(query)
		resp := chatResponse{
			ID:      "chatcmpl-mock",
			Object:  "chat.completion",
			Created: time.Now().Unix(),
			Model:   MockModel,
			Choices: []chatChoice{{
				Message:      chatMessage{Role: "assistant", Content: string(payload)},
				FinishReason: "stop",
			}},
			Usage: map[string]int{"prompt_tokens": len([]rune(query)), "completion_tokens": len(keywords)},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	return mux
}
