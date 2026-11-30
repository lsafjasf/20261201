package mockllm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExtractKeywords(t *testing.T) {
	kw := ExtractKeywords("如何配置数据库连接池的超时时间")
	joined := strings.Join(kw, ",")
	for _, want := range []string{"配置", "数据", "连接"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("关键词应包含 %q，实际 %v", want, kw)
		}
	}
}

func TestClientAgainstMockServer(t *testing.T) {
	srv := httptest.NewServer(Handler())
	defer srv.Close()

	client := NewClient(srv.URL, MockModel)
	kw, err := client.Keywords(context.Background(), "如何清理缓存数据")
	if err != nil {
		t.Fatal(err)
	}
	if len(kw) == 0 {
		t.Fatal("mock 模型应返回关键词")
	}
}

func TestClientBadEndpointFallsBackError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	_, err := NewClient(srv.URL, MockModel).Keywords(context.Background(), "测试")
	if err == nil {
		t.Fatal("故障端点应返回错误，便于调用方降级")
	}
}
