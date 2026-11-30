package engine

import (
	"strings"
	"testing"
	"time"

	"followup/internal/models"
	"followup/internal/seed"
	"followup/internal/store"
)

func testEngine(t *testing.T, clock time.Time) (*Engine, *store.Store) {
	t.Helper()
	storage, err := store.Open(t.TempDir(), seed.MustLoad())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	eng := New(storage).WithClock(func() time.Time { return clock })
	return eng, storage
}

func fixedClock() time.Time {
	return time.Date(2026, 12, 1, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))
}

func findSuggestion(t *testing.T, list []models.Suggestion, typ string) models.Suggestion {
	t.Helper()
	for _, sug := range list {
		if sug.Type == typ {
			return sug
		}
	}
	t.Fatalf("suggestion type %s not found", typ)
	return models.Suggestion{}
}

func TestGenerateUsesCommunicationAndCalendar(t *testing.T) {
	eng, _ := testEngine(t, fixedClock())

	got, err := eng.Generate("cus-1")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	quote := findSuggestion(t, got, "send_quote")
	if quote.Conflict {
		t.Fatalf("send_quote 不应冲突，实际冲突原因: %v", quote.Conflicts)
	}
	if len(quote.Basis) < 2 {
		t.Fatalf("应同时包含沟通依据和日历依据，实际 %d 条", len(quote.Basis))
	}

	demo := findSuggestion(t, got, "schedule_demo")
	if !demo.Conflict {
		t.Fatal("schedule_demo 与开放待办 task-1 重复，必须标记冲突")
	}
	found := false
	for _, reason := range demo.Conflicts {
		if contains(reason, "task-1") && contains(reason, "重复") {
			found = true
		}
	}
	if !found {
		t.Fatalf("冲突原因未说明重复待办: %v", demo.Conflicts)
	}
}

func TestGenerateFlagsChurnedCustomer(t *testing.T) {
	eng, _ := testEngine(t, fixedClock())

	got, err := eng.Generate("cus-3")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(got) == 0 {
		t.Fatal("流失客户仍应生成候选并标记冲突，而不是直接隐藏")
	}
	for _, sug := range got {
		if !sug.Conflict {
			t.Fatalf("候选 %s 必须带冲突标记", sug.ID)
		}
		hasStatusReason := false
		for _, reason := range sug.Conflicts {
			if contains(reason, "流失") {
				hasStatusReason = true
			}
		}
		if !hasStatusReason {
			t.Fatalf("未说明客户状态冲突: %v", sug.Conflicts)
		}
	}
}

func TestNoCommunicationProducesFallbackCall(t *testing.T) {
	eng, storage := testEngine(t, fixedClock())
	err := storage.Mutate(func(d *models.StoreData) error {
		d.Communications = nil
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := eng.Generate("cus-1")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(got) != 1 || got[0].Type != "followup_call" {
		t.Fatalf("无沟通时应生成单个跟进电话候选，实际 %+v", got)
	}
	if !contains(got[0].Reason, "没有任何沟通") {
		t.Fatalf("原因文案不符合预期: %s", got[0].Reason)
	}
}

func contains(haystack, needle string) bool {
	return strings.Contains(haystack, needle)
}
