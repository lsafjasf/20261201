package model

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// HTTPClient calls an OpenAI-style model endpoint. It refuses any target that
// is not a loopback address, so document content never leaves the host.
type HTTPClient struct {
	baseURL string
	model   string
	http    *http.Client
}

// NewHTTPClient validates the endpoint and builds a loopback-only client.
func NewHTTPClient(baseURL, modelName string) (*HTTPClient, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("model base url: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, errors.New("model base url must use http or https")
	}
	host, _, err := net.SplitHostPort(parsed.Host)
	if err != nil {
		host = parsed.Hostname()
	}
	if !isLoopbackHost(host) {
		return nil, fmt.Errorf("model endpoint %q is not a loopback address; only local mock models are allowed", host)
	}

	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			conn, err := dialer.DialContext(ctx, network, address)
			if err != nil {
				return nil, err
			}
			if remote, ok := conn.RemoteAddr().(*net.TCPAddr); ok && !remote.IP.IsLoopback() {
				_ = conn.Close()
				return nil, fmt.Errorf("refusing non-loopback model connection to %s", remote.IP)
			}
			return conn, nil
		},
	}

	return &HTTPClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		model:   modelName,
		http:    &http.Client{Transport: transport, Timeout: 15 * time.Second},
	}, nil
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Summarize posts the change list to the local mock endpoint.
func (c *HTTPClient) Summarize(ctx context.Context, req Request) ([]Summary, error) {
	payload, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	chatReq, err := json.Marshal(ChatRequest{
		Model: c.model,
		Messages: []ChatMessage{{
			Role:    "user",
			Content: string(payload),
		}},
	})
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.baseURL+"/v1/chat/completions", bytes.NewReader(chatReq))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("call local model: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("model endpoint returned status %d", resp.StatusCode)
	}

	var chatResp ChatResponse
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 8<<20)).Decode(&chatResp); err != nil {
		return nil, fmt.Errorf("decode model response: %w", err)
	}
	if len(chatResp.Choices) == 0 {
		return nil, errors.New("model response contained no choices")
	}

	var summaries []Summary
	if err := json.Unmarshal([]byte(chatResp.Choices[0].Message.Content), &summaries); err != nil {
		return nil, fmt.Errorf("decode model summaries: %w", err)
	}
	return summaries, nil
}
