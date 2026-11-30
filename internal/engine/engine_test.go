package engine

import (
	"testing"
	"time"

	"freshness/internal/domain"
)

func refTime() time.Time { return time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC) }

func testSources() []domain.Source {
	return []domain.Source{
		{ID: "s1", Title: "规范", Version: "v2.0", VersionTime: "2026-11-01T00:00:00Z"},
	}
}

func TestAutoClassifiesAllThreeStatuses(t *testing.T) {
	now := refTime()
	eng := New(domain.DefaultRules(), testSources())

	cases := []struct {
		name   string
		entry  domain.Entry
		status string
	}{
		{
			"高引用且复核日远 -> 最新",
			domain.Entry{ID: "a", CitationCount: 30, CreatedAt: "2026-06-01T00:00:00Z",
				NextReviewAt: "2027-06-01T00:00:00Z", Sources: []domain.SourceRef{{SourceID: "s1", CitedVersion: "v2.0"}}},
			domain.StatusFresh,
		},
		{
			"临近复核日 -> 待复核",
			domain.Entry{ID: "b", CitationCount: 10, CreatedAt: "2026-06-01T00:00:00Z",
				NextReviewAt: "2026-12-10T00:00:00Z", Sources: []domain.SourceRef{{SourceID: "s1", CitedVersion: "v2.0"}}},
			domain.StatusReview,
		},
		{
			"低引用+复核过期+条目老化 -> 可能过期",
			domain.Entry{ID: "c", CitationCount: 1, CreatedAt: "2024-01-01T00:00:00Z",
				NextReviewAt: "2026-10-01T00:00:00Z", Sources: []domain.SourceRef{{SourceID: "s1", CitedVersion: "v2.0"}}},
			domain.StatusStale,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := eng.Evaluate(tc.entry, now).Status; got != tc.status {
				t.Fatalf("期望 %s，实际 %s", tc.status, got)
			}
		})
	}
}

func TestSourceDriftReopensAndBeatsManual(t *testing.T) {
	now := refTime()
	// 来源版本高于条目引用版本。
	entry := domain.Entry{
		ID: "d", CitationCount: 30, CreatedAt: "2026-06-01T00:00:00Z",
		NextReviewAt: "2027-06-01T00:00:00Z",
		Sources:      []domain.SourceRef{{SourceID: "s1", CitedVersion: "v1.0"}},
		Manual: &domain.ManualOverride{
			Active: true, Decision: domain.ManualConfirm,
			ValidUntil: "2027-01-01T00:00:00Z",
		},
	}
	ev := New(domain.DefaultRules(), testSources()).Evaluate(entry, now)
	if ev.Status != domain.StatusReview || ev.Trigger != domain.TriggerSourceDrift || !ev.Reopened {
		t.Fatalf("漂移应强制重开，实际 status=%s trigger=%s reopened=%v", ev.Status, ev.Trigger, ev.Reopened)
	}
}

func TestManualOverrideBeatsAutoScore(t *testing.T) {
	now := refTime()
	// 自动信号很差（会落入 stale），但人工确认仍有效。
	entry := domain.Entry{
		ID: "e", CitationCount: 1, CreatedAt: "2024-01-01T00:00:00Z",
		NextReviewAt: "2026-10-01T00:00:00Z",
		Sources:      []domain.SourceRef{{SourceID: "s1", CitedVersion: "v2.0"}},
		Manual: &domain.ManualOverride{
			Active: true, Decision: domain.ManualConfirm,
			ValidUntil: "2027-01-01T00:00:00Z",
		},
	}
	ev := New(domain.DefaultRules(), testSources()).Evaluate(entry, now)
	if ev.Status != domain.StatusFresh || ev.Trigger != domain.TriggerManual {
		t.Fatalf("人工确认应优先，实际 status=%s trigger=%s", ev.Status, ev.Trigger)
	}
}

func TestResolvedDriftLetsManualWin(t *testing.T) {
	now := refTime()
	entry := domain.Entry{
		ID: "f", CitationCount: 30, CreatedAt: "2026-06-01T00:00:00Z",
		NextReviewAt: "2027-06-01T00:00:00Z",
		Sources:      []domain.SourceRef{{SourceID: "s1", CitedVersion: "v1.0"}},
		Manual: &domain.ManualOverride{
			Active: true, Decision: domain.ManualConfirm,
			ValidUntil:    "2027-01-01T00:00:00Z",
			ResolvedDrift: true,
		},
	}
	ev := New(domain.DefaultRules(), testSources()).Evaluate(entry, now)
	if ev.Status != domain.StatusFresh || ev.Trigger != domain.TriggerManual {
		t.Fatalf("已覆盖漂移的人工确认应生效，实际 status=%s trigger=%s", ev.Status, ev.Trigger)
	}
}

func TestExpiredManualFallsBackToAuto(t *testing.T) {
	now := refTime()
	entry := domain.Entry{
		ID: "g", CitationCount: 1, CreatedAt: "2024-01-01T00:00:00Z",
		NextReviewAt: "2026-10-01T00:00:00Z",
		Sources:      []domain.SourceRef{{SourceID: "s1", CitedVersion: "v2.0"}},
		Manual: &domain.ManualOverride{
			Active: true, Decision: domain.ManualConfirm,
			ValidUntil: "2026-01-01T00:00:00Z",
		},
	}
	ev := New(domain.DefaultRules(), testSources()).Evaluate(entry, now)
	if ev.Trigger != domain.TriggerAuto {
		t.Fatalf("过期人工确认应回落到自动规则，实际 trigger=%s", ev.Trigger)
	}
}
