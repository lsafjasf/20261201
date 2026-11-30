package service

import (
	"path/filepath"
	"testing"
	"time"

	"freshness/internal/domain"
	"freshness/internal/store"
)

func newTestService(t *testing.T, now time.Time) *Service {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data.json")
	st, err := store.Load(path)
	if err != nil {
		t.Fatalf("加载存储失败: %v", err)
	}
	svc := New(st)
	svc.SetClock(now)
	if err := svc.RecomputeAll(); err != nil {
		t.Fatalf("初始化失败: %v", err)
	}
	return svc
}

func TestSourceUpdateAuditsAndReopens(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	svc := newTestService(t, now)

	view, err := svc.UpdateSource("src-db", UpdateSourceRequest{Note: "新章节"})
	if err != nil {
		t.Fatalf("更新来源失败: %v", err)
	}

	var kb005 EntryView
	for _, e := range view.Entries {
		if e.ID == "kb-005" {
			kb005 = e
		}
	}
	if !kb005.Reopened || kb005.Evaluation.Trigger != domain.TriggerSourceDrift {
		t.Fatalf("kb-005 应被重开，实际 reopened=%v trigger=%s", kb005.Reopened, kb005.Evaluation.Trigger)
	}
	if kb005.Manual == nil || !kb005.Manual.Superseded {
		t.Fatalf("旧人工确认应被作废")
	}

	events := svc.Audit("kb-005", "")
	if len(events) == 0 {
		t.Fatalf("状态变化必须写入审计日志")
	}
	last := events[len(events)-1]
	if last.Trigger != domain.TriggerSourceDrift || last.ToStatus != domain.StatusReview {
		t.Fatalf("审计事件内容不符: %+v", last)
	}
}

func TestReviewThenAnotherDriftReopensAgain(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	svc := newTestService(t, now)

	if _, err := svc.UpdateSource("src-db", UpdateSourceRequest{}); err != nil {
		t.Fatal(err)
	}
	confirmed, err := svc.Review("kb-005", ReviewRequest{Decision: domain.ManualConfirm, ValidDays: 60, By: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	if confirmed.Evaluation.Status != domain.StatusFresh || confirmed.Reopened {
		t.Fatalf("复核后应为最新且关闭重开，实际 %s reopened=%v", confirmed.Evaluation.Status, confirmed.Reopened)
	}

	view, err := svc.UpdateSource("src-db", UpdateSourceRequest{})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range view.Entries {
		if e.ID == "kb-005" {
			if !e.Reopened || e.Evaluation.Trigger != domain.TriggerSourceDrift {
				t.Fatalf("来源再次更新必须重新重开，实际 reopened=%v trigger=%s", e.Reopened, e.Evaluation.Trigger)
			}
			if e.Manual.ResolvedDrift {
				t.Fatalf("resolvedDrift 应在新漂移时重置")
			}
		}
	}
}

func TestCreateEntryAndClearManual(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	svc := newTestService(t, now)

	created, err := svc.CreateEntry(CreateEntryRequest{
		Title: "新条目", Content: "c", CitationCount: 30,
		NextReviewAt: "2027-12-01T00:00:00Z", SourceIDs: []string{"src-go"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Evaluation.Status != domain.StatusFresh {
		t.Fatalf("高引用长复核期条目应为最新，实际 %s", created.Evaluation.Status)
	}

	cleared, err := svc.ClearManual("kb-006")
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Manual != nil || cleared.Evaluation.Trigger != domain.TriggerAuto {
		t.Fatalf("撤销人工确认后应回到自动规则")
	}
}

func TestClockTravelChangesStatus(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	svc := newTestService(t, now)

	before := svc.Snapshot()
	var kb002 string
	for _, e := range before.Entries {
		if e.ID == "kb-002" {
			kb002 = e.Evaluation.Status
		}
	}

	svc.SetClock(time.Date(2027, 6, 1, 0, 0, 0, 0, time.UTC))
	after := svc.Snapshot()
	for _, e := range after.Entries {
		if e.ID == "kb-002" && e.Evaluation.Status == kb002 {
			t.Fatalf("时间旅行到复核日后状态应变化，仍为 %s", kb002)
		}
	}
}
