package service

import (
	"errors"
	"path/filepath"
	"testing"

	"leadscore/internal/domain"
	"leadscore/internal/store"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "leads.json"))
	if err != nil {
		t.Fatalf("store open: %v", err)
	}
	return New(st)

}

func hotAttrs() domain.Attributes {
	return domain.Attributes{
		Industry: "科技/软件", CompanySize: 500, WebsiteVisits: 25,
		EmailOpens: 12, DemoRequested: true, WhitepaperDownload: true,
		LastActivityDays: 1, ContactTitle: "总监",
	}
}

func TestManualScoreFreezesAndBlocksAutoUpdate(t *testing.T) {
	svc := newTestService(t)
	lead, err := svc.Create(CreateInput{Company: "甲公司", Attributes: hotAttrs(), Operator: "sys"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ManualScore(lead.ID, ManualInput{Score: 55, Reason: "测试", Operator: "alice"}); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetLead(lead.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Frozen || got.Score != 55 {
		t.Fatalf("人工改分后应冻结且分数为 55，got frozen=%v score=%d", got.Frozen, got.Score)
	}
	attrs := hotAttrs()
	attrs.WebsiteVisits = 0
	_, err = svc.Update(lead.ID, UpdateInput{Attributes: &attrs})
	if !errors.Is(err, ErrFrozen) {
		t.Fatalf("冻结线索普通更新应返回 ErrFrozen，got %v", err)
	}
	if _, err := svc.Update(lead.ID, UpdateInput{Attributes: &attrs, ExplicitRescore: true, Operator: "alice"}); err != nil {
		t.Fatalf("明确重算应允许更新，got %v", err)
	}
	got, _ = svc.GetLead(lead.ID)
	if got.Frozen {
		t.Fatal("明确重算后应解除冻结")
	}
}

func TestDriftEventAndReasons(t *testing.T) {
	svc := newTestService(t)
	lead, _ := svc.Create(CreateInput{Company: "乙公司", Attributes: domain.Attributes{LastActivityDays: 60}, Operator: "sys"})
	_, err := svc.Update(lead.ID, UpdateInput{Attributes: &domain.Attributes{
		LastActivityDays: 1, DemoRequested: true, WebsiteVisits: 25,
		CompanySize: 1000, EmailOpens: 12, ContactTitle: "总监", Industry: "科技/软件",
	}})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := svc.GetLead(lead.ID)
	ev := got.History[len(got.History)-1]
	if !ev.Drift {
		t.Fatal("超过阈值的变化应标记为漂移事件")
	}
	if len(ev.Reasons) == 0 {
		t.Fatal("漂移事件应包含触发原因（因子变化）")
	}
	if ev.Reasons[0].Points < ev.Reasons[len(ev.Reasons)-1].Points {
		t.Fatal("漂移原因应按变化绝对值降序排列")
	}
}

func TestMergeAndUndoRoundTrip(t *testing.T) {
	svc := newTestService(t)
	a, _ := svc.Create(CreateInput{
		Company: "Acme Inc.", Email: "x@acme.com", Phone: "13800138000",
		Sources:    []domain.Source{{Name: "官网"}},
		Attributes: hotAttrs(), Operator: "sys",
	})
	b, _ := svc.Create(CreateInput{
		Company: "Acme Ltd", Email: "x@acme.com", Phone: "+8613800138000",
		Sources:    []domain.Source{{Name: "展会"}},
		Attributes: domain.Attributes{WebsiteVisits: 2}, Operator: "sys",
	})

	groups := svc.FindDuplicates()
	if len(groups) != 1 || len(groups[0].Leads) != 2 {
		t.Fatalf("应检测到 1 组 2 条重复，got %+v", groups)
	}
	rec, err := svc.Merge(MergeInput{LeadIDs: []string{a.ID, b.ID}, Operator: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	survivor, _ := svc.GetLead(a.ID)
	if len(survivor.Sources) != 2 {
		t.Fatalf("合并后来源应做并集保留，got %v", survivor.Sources)
	}
	merged, _ := svc.GetLead(b.ID)
	if merged.Status != domain.StatusMerged || merged.MergedInto != a.ID {
		t.Fatal("被并线索应标记为 merged 并指向保留线索")
	}
	if _, err := svc.UndoMerge(rec.ID, "bob"); err != nil {
		t.Fatal(err)
	}
	restored, _ := svc.GetLead(b.ID)
	if restored.Status != domain.StatusActive || len(restored.Sources) != 1 {
		t.Fatalf("撤销后被并线索应按快照还原，got status=%s sources=%v", restored.Status, restored.Sources)
	}
	if _, err := svc.UndoMerge(rec.ID, "bob"); !errors.Is(err, ErrAlreadyUndone) {
		t.Fatalf("重复撤销应返回 ErrAlreadyUndone，got %v", err)
	}
}
