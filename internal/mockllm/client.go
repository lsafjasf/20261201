package mockllm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Client calls an OpenAI-compatible chat/completions endpoint.
type Client struct {
	BaseURL string
	Model   string
	HTTP    *http.Client
}

func NewClient(baseURL, model string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Model:   model,
		HTTP:    &http.Client{Timeout: 10 * time.Second},
	}
}

type keywordPayload struct {
	Keywords []string `json:"keywords"`
}

// Keywords asks the model to extract search keywords from a natural-language
// query. A transport/parse failure returns an error so callers can fall back
// to local tokenization instead of failing the search.
func (c *Client) Keywords(ctx context.Context, query string) ([]string, error) {
	body, err := json.Marshal(chatRequest{
		Model: c.Model,
		Messages: []chatMessage{
			{Role: "system", Content: "你是检索关键词提取器，只输出 JSON：{\"keywords\": [...]}。"},
			{Role: "user", Content: query},
		},
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.BaseURL+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("调用模型失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("模型返回状态 %d", resp.StatusCode)
	}
	var decoded chatResponse
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		return nil, fmt.Errorf("解析模型响应失败: %w", err)
	}
	if len(decoded.Choices) == 0 {
		return nil, fmt.Errorf("模型响应为空")
	}
	var payload keywordPayload
	if err := json.Unmarshal([]byte(decoded.Choices[0].Message.Content), &payload); err != nil {
		return nil, fmt.Errorf("模型输出不是关键词 JSON: %w", err)
	}
	return payload.Keywords, nil
}
