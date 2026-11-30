package conflict

import (
	"errors"
	"testing"
	"time"
)

func seededService(t *testing.T) (*Service, time.Time) {
	t.Helper()
	now := time.Date(2026, 12, 1, 8, 30, 0, 0, time.UTC)
	service, err := NewService(t.TempDir(), func() time.Time { return now })
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return service, now
}

func TestSeedAndActionHistory(t *testing.T) {
	service, _ := seededService(t)
	snapshot := service.Snapshot()
	if len(snapshot.Conflicts) != 4 {
		t.Fatalf("got %d seeded conflicts, want 4", len(snapshot.Conflicts))
	}
	if snapshot.Stats.Pending != 1 || snapshot.Stats.Reopened != 1 ||
		snapshot.Stats.Confirmed != 1 || snapshot.Stats.FalsePositive != 1 {
		t.Fatalf("unexpected seed stats: %+v", snapshot.Stats)
	}

	conflict, err := service.Action("cf-remote", ActionRequest{
		Action: "confirm",
		Note:   "两套口径同时有效，待明确适用边界。",
	})
	if err != nil {
		t.Fatalf("Action: %v", err)
	}
	if conflict.Status != StatusConfirmed {
		t.Fatalf("status = %q, want confirmed", conflict.Status)
	}
	if len(conflict.History) != 2 {
		t.Fatalf("history length = %d, want 2", len(conflict.History))
	}
	last := conflict.History[len(conflict.History)-1]
	if last.Action != "confirm" || last.Actor != "资料治理员" {
		t.Fatalf("unexpected last event: %+v", last)
	}
}

func TestSourceUpdateReopensHandledConflict(t *testing.T) {
	service, now := seededService(t)
	if _, err := service.Action("cf-remote", ActionRequest{Action: "confirm", Note: "确认冲突"}); err != nil {
		t.Fatalf("confirm action: %v", err)
	}

	result, err := service.UpdateDocument("doc-tech-remote", DocumentUpdateRequest{
		Topic: "远程办公额度", Source: "技术中心", Authority: 4,
		Text: "技术中心成员每周可远程办公 3 天，按周批量审批。",
		Note: "更新试行方案。",
	})
	if err != nil {
		t.Fatalf("UpdateDocument: %v", err)
	}
	if result.Document.CurrentVersion != 3 {
		t.Fatalf("version = %d, want 3", result.Document.CurrentVersion)
	}
	if len(result.Document.Versions) != 3 {
		t.Fatalf("retained versions = %d, want 3", len(result.Document.Versions))
	}
	if result.Check.Reopened != 1 {
		t.Fatalf("reopened = %d, want 1", result.Check.Reopened)
	}

	snapshot := service.Snapshot()
	conflict := conflictByID(snapshot.Conflicts, "cf-remote")
	if conflict == nil {
		t.Fatal("cf-remote missing")
	}
	if conflict.Status != StatusReopened {
		t.Fatalf("status = %q, want reopened", conflict.Status)
	}
	if conflict.Left.Version != 4 || conflict.Right.Version != 3 {
		t.Fatalf("claims versions = %d/%d, want 4/3", conflict.Left.Version, conflict.Right.Version)
	}
	if len(conflict.History) != 3 {
		t.Fatalf("history length = %d, want 3", len(conflict.History))
	}
	last := conflict.History[len(conflict.History)-1]
	if last.Action != "reopened" || last.FromStatus != StatusConfirmed || last.ToStatus != StatusReopened {
		t.Fatalf("unexpected reopen event: %+v", last)
	}
	if last.At != nowRFC3339(now) {
		t.Fatalf("event time = %q, want %q", last.At, nowRFC3339(now))
	}
}

func TestPersistenceAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 1, 8, 30, 0, 0, time.UTC)
	service, err := NewService(dir, func() time.Time { return now })
	if err != nil {
		t.Fatalf("first NewService: %v", err)
	}
	if _, err := service.Action("cf-log", ActionRequest{Action: "false_positive", Note: "新版本已统一口径"}); err != nil {
		t.Fatalf("action: %v", err)
	}

	restarted, err := NewService(dir, func() time.Time { return now.Add(time.Hour) })
	if err != nil {
		t.Fatalf("restarted NewService: %v", err)
	}
	conflict := conflictByID(restarted.Snapshot().Conflicts, "cf-log")
	if conflict == nil {
		t.Fatal("cf-log missing after reload")
	}
	if conflict.Status != StatusFalsePositive || len(conflict.History) != 3 {
		t.Fatalf("persisted conflict = %+v", conflict)
	}
}

func TestCheckAndValidation(t *testing.T) {
	service, _ := seededService(t)
	check, err := service.Check()
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if check.Pairs != 4 || check.Created != 0 || check.Updated != 0 || check.Reopened != 0 {
		t.Fatalf("unexpected unchanged check result: %+v", check)
	}

	if _, err := service.Action("missing", ActionRequest{Action: "confirm"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing conflict error = %v", err)
	}
	if _, err := service.Action("cf-remote", ActionRequest{Action: "approve"}); !errors.Is(err, ErrInvalidAction) {
		t.Fatalf("invalid action error = %v", err)
	}
	if _, err := service.UpdateDocument("doc-tech-remote", DocumentUpdateRequest{
		Topic: "远程办公额度", Source: "技术中心", Authority: 9, Text: "文本",
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid authority error = %v", err)
	}
}

func conflictByID(conflicts []Conflict, id string) *Conflict {
	for index := range conflicts {
		if conflicts[index].ID == id {
			return &conflicts[index]
		}
	}
	return nil
}
