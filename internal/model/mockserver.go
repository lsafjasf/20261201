package model

import (
	"encoding/json"
	"net/http"
)

// MockMux 返回本地 mock 模型的路由，可挂到任意 ServeMux 上。
// 协议与 OpenAI Chat Completions 兼容，便于后续替换真实模型。
func MockMux() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/chat/completions", MockChatCompletions)
	return mux
}

// MockChatCompletions 处理一次本地 mock 的 chat completion 请求。
func MockChatCompletions(w http.ResponseWriter, r *http.Request) {
	var req chatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Messages) == 0 {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	var input ExplainInput
	if err := json.Unmarshal([]byte(req.Messages[len(req.Messages)-1].Content), &input); err != nil {
		http.Error(w, `{"error":"invalid explain input"}`, http.StatusBadRequest)
		return
	}

	result := Generate(input)
	payload, _ := json.Marshal(result)
	resp := map[string]any{
		"model":   "local-mock",
		"choices": []map[string]any{{"index": 0, "message": chatMessage{Role: "assistant", Content: string(payload)}}},
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}
