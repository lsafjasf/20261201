package model

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"policy-diff/internal/store"
)

func samplePair(typ store.ChangeType, oldText, newText string) store.DiffPair {
	pair := store.DiffPair{Type: typ, GroupID: 0, OldIndex: 1, NewIndex: 1}
	if oldText != "" {
		pair.Old = &store.Clause{Number: "第二条", Text: oldText}
	}
	if newText != "" {
		pair.New = &store.Clause{Number: "第二条", Text: newText}
	}
	return pair
}

func TestGenerateForEachType(t *testing.T) {
	cases := []struct {
		name      string
		typ       store.ChangeType
		oldText   string
		newText   string
		wantTitle string
	}{
		{"新增", store.ChangeAdded, "", "第二条 新增的审批流程要求内容。", "新增条款说明"},
		{"删除", store.ChangeDeleted, "第二条 被废止的旧流程要求内容。", "", "删除条款说明"},
		{"表述变化", store.ChangeModified, "第二条 原来的审批要求是三天内。", "第二条 新的审批要求是一天内。", "表述变化说明"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pair := samplePair(tc.typ, tc.oldText, tc.newText)
			if tc.typ == store.ChangeModified {
				pair.OldSegs, pair.NewSegs = charSegsForTest(tc.oldText, tc.newText)
			}
			group := store.Group{ID: 0, Type: tc.typ, PairIndex: []int{0}}
			input := BuildInput([]store.DiffPair{pair}, group)
			result := Generate(input)

			if result.Title != tc.wantTitle {
				t.Errorf("标题期望 %q，实际 %q", tc.wantTitle, result.Title)
			}
			if result.Summary == "" || result.Explanation == "" {
				t.Fatalf("说明内容不能为空: %+v", result)
			}
			if !strings.Contains(result.Explanation, "第二条") {
				t.Errorf("说明应引用对应条号，实际: %s", result.Explanation)
			}
		})
	}
}

func TestClientFallsBackToLocalMock(t *testing.T) {
	client := NewClient("http://127.0.0.1:1/unreachable")
	input := ExplainInput{
		GroupType: store.ChangeAdded,
		Items:     []ChangeItem{{Type: store.ChangeAdded, NewNumber: "第九条", NewText: "第九条 远程办公参照执行。"}},
	}
	result, source, err := client.Explain(context.Background(), input)
	if err != nil {
		t.Fatalf("回退本地 mock 不应返回错误: %v", err)
	}
	if source != "mock" || result.Explanation == "" {
		t.Fatalf("期望回退 mock 并生成说明，source=%s result=%+v", source, result)
	}
}

func TestClientUsesMockHTTPEndpoint(t *testing.T) {
	server := httptest.NewServer(MockMux())
	defer server.Close()

	client := NewClient(server.URL + "/v1/chat/completions")
	input := ExplainInput{
		GroupType: store.ChangeDeleted,
		Items:     []ChangeItem{{Type: store.ChangeDeleted, OldNumber: "第七条", OldText: "第七条 旷工扣发全勤奖。"}},
	}
	result, source, err := client.Explain(context.Background(), input)
	if err != nil {
		t.Fatalf("HTTP mock 调用失败: %v", err)
	}
	if source != "model" {
		t.Errorf("期望来源 model，实际 %s", source)
	}
	if !strings.Contains(result.Explanation, "第七条") {
		t.Fatalf("HTTP mock 返回说明异常: %s", result.Explanation)
	}
}

func TestMockServerRejectsBadPayload(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader("{bad"))
	rec := httptest.NewRecorder()
	MockChatCompletions(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("期望 400，实际 %d", rec.Code)
	}
}

// charSegsForTest 构造最小字符片段，让 BuildInput 能提取到增删词，
// 避免测试直接依赖 diff 包（diff 已在自身测试中覆盖分段逻辑）。
func charSegsForTest(oldText, newText string) ([]store.Segment, []store.Segment) {
	return []store.Segment{{Text: oldText, Equal: false}},
		[]store.Segment{{Text: newText, Equal: false}}
}
