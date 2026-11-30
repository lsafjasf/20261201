package model

import (
	"context"
	"fmt"
)

// MockName identifies the deterministic local model.
const MockName = "local-mock-diff-summary-v1"

// MockClient generates deterministic summaries without any network access.
type MockClient struct{}

// NewMock returns the local mock model client.
func NewMock() MockClient { return MockClient{} }

// Summarize implements Client with rule-based, reviewable output.
func (MockClient) Summarize(_ context.Context, req Request) ([]Summary, error) {
	summaries := make([]Summary, 0, len(req.Changes))
	for _, change := range req.Changes {
		summary := Summary{
			RowID: change.RowID,
			Type:  change.Type,
			Model: MockName,
		}
		switch change.Type {
		case Added:
			summary.Title = "新增段落"
			summary.Detail = fmt.Sprintf("新文档新增内容：%s", clip(change.NewPreview))
		case Removed:
			summary.Title = "删除段落"
			summary.Detail = fmt.Sprintf("旧文档中的段落被移除：%s", clip(change.OldPreview))
		case Modified:
			summary.Title = "语义修改"
			summary.Detail = fmt.Sprintf(
				"段落语义保持相近（相似度 %.0f%%），原文“%s”调整为“%s”",
				change.Similarity*100,
				clip(change.OldPreview),
				clip(change.NewPreview),
			)
		default:
			continue
		}
		summaries = append(summaries, summary)
	}
	return summaries, nil
}

func clip(preview string) string {
	const maxRunes = 40
	runes := []rune(preview)
	if len(runes) <= maxRunes {
		if preview == "" {
			return "（空段落）"
		}
		return preview
	}
	return string(runes[:maxRunes]) + "…"
}
