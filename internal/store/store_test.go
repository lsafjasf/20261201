package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"churnlens/internal/classifier"
	"churnlens/internal/domain"
)

func newTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	payload := userFile{Users: []domain.User{{
		ID: "U-TEST", Name: "测试用户", Company: "示例公司", Plan: "Pro", MRR: 5000,
		ChurnDate: "2026-11-06", TenureMonth: 12, Owner: "测试运营",
		Signals: domain.Signals{
			BillingIncreasePct: 38, UsageDropPct: 62, SupportTickets: 2,
			FeatureRequests: []string{"API 批量导出", "审批工作流"}, CompetitorMentions: 1,
			NPS: 4, LastActiveDays: 18,
			Feedback: "续费报价上涨太多，预算有压力；API 和审批功能也没有补齐。",
		},
	}}}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "users.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	return st, dir
}

func TestAdjustAppendsVersionWithoutOverwritingHistory(t *testing.T) {
	st, dir := newTestStore(t)
	historyBefore := st.History("U-TEST")
	if len(historyBefore) == 0 {
		t.Fatal("expected seed classifications")
	}
	previous := historyBefore[0]
	newPrimary := "feature"
	if previous.PrimaryReason == "feature" {
		newPrimary = "price"
	}
	created, err := st.Adjust("U-TEST", Adjustment{
		PrimaryReason: newPrimary, SecondaryReasons: []string{},
		Note: "人工复核：经营沟通确认预算与能力缺口并存，调整主因排序。", Actor: "运营甲",
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Version != previous.Version+1 {
		t.Fatalf("new version = %d, want %d", created.Version, previous.Version+1)
	}
	if created.PrimaryReason != newPrimary {
		t.Fatalf("manual primary = %q, want %q", created.PrimaryReason, newPrimary)
	}
	historyAfter := st.History("U-TEST")
	if len(historyAfter) != len(historyBefore)+1 {
		t.Fatalf("history length = %d, want %d", len(historyAfter), len(historyBefore)+1)
	}
	storedPrevious, ok := st.Version("U-TEST", previous.ID)
	if !ok {
		t.Fatal("previous version missing")
	}
	if !reflect.DeepEqual(storedPrevious, previous) {
		t.Fatal("previous version was mutated")
	}
	reloaded, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reloaded.Version("U-TEST", created.ID); !ok {
		t.Fatal("new version was not persisted")
	}
}

func TestAnalyzeAndAppendOnlyCreatesVersionOnChange(t *testing.T) {
	st, _ := newTestStore(t)
	latest, ok := st.Latest("U-TEST")
	if !ok {
		t.Fatal("missing latest classification")
	}
	cfg := domain.EngineConfig{
		Strategy: latest.Strategy, RuleVersion: latest.RuleVersion, ModelVersion: latest.ModelVersion,
	}
	_, changed, err := st.AnalyzeAndAppend("U-TEST", cfg, latest.Note, latest.Actor)
	if !errors.Is(err, ErrNoChange) || changed {
		t.Fatalf("same analysis: changed=%v err=%v, want ErrNoChange", changed, err)
	}

	changedConfig := classifier.DefaultConfig()
	if changedConfig.Strategy == latest.Strategy &&
		changedConfig.RuleVersion == latest.RuleVersion &&
		changedConfig.ModelVersion == latest.ModelVersion {
		changedConfig.Strategy = classifier.StrategyRules
		changedConfig.RuleVersion = classifier.RuleV202610
		changedConfig.ModelVersion = classifier.ModelV2
	}
	version, changed, err := st.AnalyzeAndAppend("U-TEST", changedConfig, "换用另一归因引擎复核", "系统任务")
	if err != nil {
		t.Fatal(err)
	}
	if !changed || version.Version != latest.Version+1 {
		t.Fatalf("changed version = %+v, changed=%v", version, changed)
	}
	if version.BasedOnVersionID != latest.ID {
		t.Fatalf("basedOnVersionId = %q, want %q", version.BasedOnVersionID, latest.ID)
	}
}
