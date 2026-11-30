package model

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// Client 是模型客户端。Endpoint 为空或请求失败时回退本地 mock，
// 保证“模型接本地 mock”在离线环境同样可用。
type Client struct {
	Endpoint string
	HTTP     *http.Client
}

// NewClient 创建模型客户端。
func NewClient(endpoint string) *Client {
	return &Client{
		Endpoint: endpoint,
		HTTP:     &http.Client{Timeout: 10 * time.Second},
	}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
}

// Explain 为一组变化生成简短说明，返回说明内容与来源（mock/model）。
func (c *Client) Explain(ctx context.Context, input ExplainInput) (ExplainResult, string, error) {
	if c.Endpoint == "" {
		return Generate(input), "mock", nil
	}

	payload, err := json.Marshal(input)
	if err != nil {
		return ExplainResult{}, "", err
	}
	reqBody, _ := json.Marshal(chatRequest{
		Model: "local-mock",
		Messages: []chatMessage{
			{Role: "system", Content: "你是制度文件对照助手，基于输入的变化分组输出简短中文说明，且必须返回 JSON。"},
			{Role: "user", Content: string(payload)},
		},
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return Generate(input), "mock", nil
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Generate(input), "mock", nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Generate(input), "mock", nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Generate(input), "mock", nil
	}

	var chat chatResponse
	if err := json.Unmarshal(raw, &chat); err != nil || len(chat.Choices) == 0 {
		return Generate(input), "mock", nil
	}

	result, err := parseResult(chat.Choices[0].Message.Content)
	if err != nil {
		return Generate(input), "mock", nil
	}
	return result, "model", nil
}

func parseResult(content string) (ExplainResult, error) {
	start := strings.Index(content, "{")
	end := strings.LastIndex(content, "}")
	if start < 0 || end <= start {
		return ExplainResult{}, io.ErrUnexpectedEOF
	}
	var result ExplainResult
	if err := json.Unmarshal([]byte(content[start:end+1]), &result); err != nil {
		return ExplainResult{}, err
	}
	if result.Title == "" || result.Explanation == "" {
		return ExplainResult{}, io.ErrUnexpectedEOF
	}
	return result, nil
}
