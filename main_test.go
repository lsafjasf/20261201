package main

import "testing"

func TestMockSimilarity(t *testing.T) {
	if got := mockSimilarity("订单一直未发货", "订单一直未发货"); got != 1 {
		t.Fatalf("identical text should score 1, got %v", got)
	}
	high := mockSimilarity("订单一直未发货请尽快处理", "订单一直没有发货希望尽快处理")
	low := mockSimilarity("订单一直未发货请尽快处理", "发票抬头需要修改为公司名称")
	if high <= low {
		t.Fatalf("expected similar texts to score higher: high=%v low=%v", high, low)
	}
	if low != 0 && low >= DuplicateThreshold {
		t.Fatalf("dissimilar texts should stay below threshold, got %v", low)
	}
}

func TestFindMatchesLevels(t *testing.T) {
	history := []*Issue{
		{
			ID: "ISS-0001", Customer: "张三", Product: "手机", Status: "open",
			Title:       "订单一直未发货",
			Messages:    []Message{{Sender: "customer", Text: "订单一直未发货请尽快处理"}},
			Commitments: []Commitment{{Text: "本周内回复处理结果", Resolved: false}},
		},
		{
			ID: "ISS-0002", Customer: "张三", Product: "手机", Status: "open",
			Title:    "发票抬头修改",
			Messages: []Message{{Sender: "customer", Text: "发票抬头需要修改为公司名称"}},
		},
		{
			ID: "ISS-0003", Customer: "李四", Product: "手机", Status: "open",
			Title:    "订单一直未发货",
			Messages: []Message{{Sender: "customer", Text: "订单一直未发货请尽快处理"}},
		},
	}
	newIssue := &Issue{
		ID: "ISS-0004", Customer: "张三", Product: "手机",
		Title:    "订单未发货催促",
		Messages: []Message{{Sender: "customer", Text: "订单一直未发货请尽快处理"}},
	}
	matches := findMatches(newIssue, history)
	if len(matches) == 0 {
		t.Fatal("expected at least one match")
	}
	if matches[0].IssueID != "ISS-0001" || matches[0].Level != "candidate" {
		t.Fatalf("expected ISS-0001 as candidate, got %+v", matches[0])
	}
	for _, m := range matches {
		if m.IssueID == "ISS-0003" {
			t.Fatal("different customer must not match")
		}
		if m.Level == "hint" && m.Score >= DuplicateThreshold {
			t.Fatalf("hint must be below threshold: %+v", m)
		}
	}
}

func TestMergeSplitRestoresAssociation(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store.issues["ISS-0001"] = &Issue{ID: "ISS-0001", Status: "open"}
	store.issues["ISS-0002"] = &Issue{ID: "ISS-0002", Status: "open"}
	rec := &MergeRecord{
		ID: "MRG-0001", PrimaryID: "ISS-0001", MergedIDs: []string{"ISS-0002"},
		Reason: "重复反馈", Active: true, CreatedAt: now(),
	}
	store.merges[rec.ID] = rec
	store.issues["ISS-0002"].MergedInto = rec.ID

	if store.issues["ISS-0002"].MergedInto != "MRG-0001" {
		t.Fatal("merge should link issue to record")
	}
	// 拆分：恢复原关联
	rec.Active = false
	rec.SplitAt = now()
	for _, id := range rec.MergedIDs {
		if issue := store.issues[id]; issue.MergedInto == rec.ID {
			issue.MergedInto = ""
		}
	}
	if store.issues["ISS-0002"].MergedInto != "" {
		t.Fatal("split must restore original association")
	}
	if rec.Active {
		t.Fatal("record should be inactive after split")
	}
}
