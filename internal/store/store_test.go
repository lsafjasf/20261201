package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestStoreCRUDAndFilter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db.json")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	h := &Handover{
		TicketID: "TK-1", TicketSubject: "测试主题", Customer: "客户A",
		Priority: "紧急", FromAgent: "客服-甲", ToAgent: "专家-乙",
		Reason: "升级测试", Status: "pending",
		Draft: HandoverDraft{
			Summary: "摘要", Risks: []string{"风险"},
			Commitments: []string{"承诺"}, NextActions: []string{"动作"},
		},
		CreatedAt: time.Now(),
	}
	created, err := st.CreateHandover(h)
	if err != nil {
		t.Fatal(err)
	}
	if created.ID != "HO-0001" {
		t.Fatalf("首个编号应为 HO-0001，实际 %s", created.ID)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.ListHandovers(HandoverFilter{Keyword: "测试主题"}); len(got) != 1 {
		t.Fatalf("关键词筛选应命中 1 条，实际 %d", len(got))
	}
	if got := reopened.ListHandovers(HandoverFilter{Status: "accepted"}); len(got) != 0 {
		t.Fatalf("状态筛选不应命中，实际 %d", len(got))
	}

	now := time.Now()
	updated, err := reopened.UpdateHandover("HO-0001", func(h *Handover) error {
		h.Status = "accepted"
		h.AcceptedAt = &now
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != "accepted" || updated.AcceptedAt == nil {
		t.Fatalf("接手状态未正确更新: %+v", updated)
	}

	_, err = reopened.UpdateHandover("HO-9999", func(h *Handover) error { return nil })
	if err != ErrNotFound {
		t.Fatalf("不存在的记录应返回 ErrNotFound，实际 %v", err)
	}
}
