package mockmodel

import (
	"strings"
	"testing"
	"time"

	"handover/internal/store"
)

func sampleTicket() *store.Ticket {
	base := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	return &store.Ticket{
		ID: "TK-TEST", Subject: "断网投诉测试单", Category: "网络故障",
		Priority: "紧急", Messages: []store.Message{
			{Role: "customer", Author: "客户甲", CreatedAt: base,
				Content: "我家断网两天了，如果今天修不好我就去工信部投诉并要求赔偿损失。"},
			{Role: "agent", Author: "客服乙", CreatedAt: base.Add(time.Minute),
				Content: "非常抱歉，我承诺今天18点前安排工程师上门，并在15点前给您回电。"},
			{Role: "agent", Author: "客服乙", CreatedAt: base.Add(2 * time.Minute),
				Content: "请技术组协助排查光衰问题，接手后第一时间联系客户确认现状。"},
		},
	}
}

func TestGenerateExtractsSections(t *testing.T) {
	draft := Generate(sampleTicket(), "需要技术专家现场排障")

	if !strings.Contains(draft.Summary, "断网投诉测试单") {
		t.Fatalf("摘要缺少工单信息: %q", draft.Summary)
	}
	if len(draft.Risks) == 0 || !strings.Contains(draft.Risks[0], "工信部") {
		t.Fatalf("未正确抽取风险句: %v", draft.Risks)
	}
	foundCommitment := false
	for _, c := range draft.Commitments {
		if strings.Contains(c, "18点前") {
			foundCommitment = true
		}
	}
	if !foundCommitment {
		t.Fatalf("未抽取到带时限的客户承诺: %v", draft.Commitments)
	}
	foundDeadlineAction := false
	for _, a := range draft.NextActions {
		if strings.Contains(a, "18点前") || strings.Contains(a, "15点前") {
			foundDeadlineAction = true
		}
	}
	if !foundDeadlineAction {
		t.Fatalf("下一步动作缺少承诺时限: %v", draft.NextActions)
	}
	for _, section := range [][]string{draft.Risks, draft.Commitments, draft.NextActions} {
		if len(section) > maxItems {
			t.Fatalf("每个分段最多 %d 条，实际 %d", maxItems, len(section))
		}
	}
}

func TestGenerateFallbackWhenNoSignal(t *testing.T) {
	ticket := &store.Ticket{
		ID: "TK-EMPTY", Subject: "咨询类工单", Category: "咨询", Priority: "中",
		Messages: []store.Message{
			{Role: "customer", Content: "你好，我想了解一下套餐内容。"},
			{Role: "agent", Content: "好的，为您介绍当前在售套餐。"},
		},
	}
	draft := Generate(ticket, "")
	if len(draft.Risks) == 0 || len(draft.Commitments) == 0 || len(draft.NextActions) == 0 {
		t.Fatalf("无信号时应给出兜底内容: %+v", draft)
	}
}
