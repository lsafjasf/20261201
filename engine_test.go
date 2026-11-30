package main

import (
	"testing"
	"time"
)

func sig(id, typ, level string, dayOffset int, status string) Signal {
	return Signal{
		ID: id, OppID: "o1", Type: typ, Level: level, Status: status,
		OccurredAt: time.Date(2026, 1, dayOffset, 10, 0, 0, 0, time.UTC),
	}
}

func TestConflictShownSideBySide(t *testing.T) {
	opp := Opportunity{ID: "o1", Stage: "商务谈判"}
	signals := []Signal{
		sig("s1", SigFeedback, LevelHigh, 10, SigActive), // 旧：消极
		sig("s2", SigFeedback, LevelLow, 20, SigActive),  // 新：积极
	}
	a := assess(opp, signals)
	if !a.HasConflict || a.Overall != "conflict" {
		t.Fatalf("期望整体标记为冲突, got overall=%s", a.Overall)
	}
	var dv DimensionView
	for _, d := range a.Dimensions {
		if d.Type == SigFeedback {
			dv = d
		}
	}
	if !dv.Conflict {
		t.Fatal("反馈维度应标记为冲突")
	}
	if dv.Level != "" {
		t.Fatalf("冲突维度不应取最高风险, got level=%s", dv.Level)
	}
	if len(dv.Signals) != 2 || dv.Signals[0].ID != "s1" || dv.Signals[1].ID != "s2" {
		t.Fatal("冲突信号应按发生时间升序并列")
	}
}

func TestNoConflictTakesMaxAcrossDimensions(t *testing.T) {
	opp := Opportunity{ID: "o1", Stage: "方案报价"}
	signals := []Signal{
		sig("s1", SigCommGap, LevelMedium, 5, SigActive),
		sig("s2", SigTodoOverdue, LevelHigh, 3, SigActive),
	}
	a := assess(opp, signals)
	if a.HasConflict {
		t.Fatal("不应误判冲突")
	}
	if a.Overall != LevelHigh {
		t.Fatalf("无冲突时整体取各维度最高, got %s", a.Overall)
	}
}

func TestDisposedSignalsExcluded(t *testing.T) {
	opp := Opportunity{ID: "o1", Stage: "需求确认"}
	signals := []Signal{
		sig("s1", SigCommGap, LevelHigh, 5, SigDisposed),
		sig("s2", SigFeedback, LevelLow, 4, SigDismissed),
	}
	a := assess(opp, signals)
	if a.Overall != "none" || len(a.Dimensions) != 0 {
		t.Fatalf("已处置/忽略信号不应参与评估, got %+v", a)
	}
}

func TestStageRegressionGeneratesSignal(t *testing.T) {
	s := &Store{path: t.TempDir() + "/store.json", data: Data{
		Opportunities: []Opportunity{{ID: "o1", Stage: "商务谈判"}},
	}}
	_, regressed, err := s.ChangeStage("o1", "需求确认")
	if err != nil {
		t.Fatal(err)
	}
	if regressed == nil {
		t.Fatal("阶段回退应自动生成信号")
	}
	if regressed.Type != SigStageRegress || regressed.Count != 2 || regressed.Level != LevelHigh {
		t.Fatalf("回退信号内容不符: %+v", regressed)
	}
	// 推进阶段不应生成回退信号
	if _, r2, err := s.ChangeStage("o1", "方案报价"); err != nil || r2 != nil {
		t.Fatalf("阶段推进不应生成回退信号: %v %+v", err, r2)
	}
}

func TestSignalsSortedByOccurredAt(t *testing.T) {
	data := Data{Signals: []Signal{
		sig("s3", SigCommGap, LevelLow, 9, SigActive),
		sig("s1", SigCommGap, LevelLow, 2, SigActive),
		sig("s2", SigCommGap, LevelLow, 5, SigActive),
	}}
	got := signalsOf(data, "o1")
	for i, want := range []string{"s1", "s2", "s3"} {
		if got[i].ID != want {
			t.Fatalf("位置 %d 期望 %s, got %s", i, want, got[i].ID)
		}
	}
}
