package main

import (
	"path/filepath"
	"testing"
	"time"
)

func testNow() time.Time {
	location := time.FixedZone("Asia/Shanghai", 8*60*60)
	return time.Date(2026, 12, 1, 12, 0, 0, 0, location)
}

func newTestStore(t *testing.T, now time.Time) *Store {
	t.Helper()
	model := NewMockModel()
	store := &Store{
		path:  filepath.Join(t.TempDir(), "store.json"),
		model: model,
		data:  seedData(model, now),
	}
	if err := store.saveLocked(); err != nil {
		t.Fatalf("seed store: %v", err)
	}
	return store
}

func findTopicBySignature(report Report, signature string) *TopicView {
	for i := range report.Topics {
		if report.Topics[i].Signature == signature {
			return &report.Topics[i]
		}
	}
	return nil
}

func TestReportDeduplicatesAcrossTimeAndDepartments(t *testing.T) {
	now := testNow()
	store := newTestStore(t, now)

	report, err := store.Report("quarter", "all", now)
	if err != nil {
		t.Fatalf("quarter report: %v", err)
	}
	if report.Totals.UniqueCount != 11 || report.Totals.EvidenceCount != 59 {
		t.Fatalf("quarter totals = %d topics / %d evidence, want 11 / 59",
			report.Totals.UniqueCount, report.Totals.EvidenceCount)
	}
	export := findTopicBySignature(report, "intent:export-report")
	if export == nil {
		t.Fatal("export topic missing")
	}
	if export.EvidenceCount != 11 || export.TenantCount != 4 || export.DepartmentCount != 6 {
		t.Fatalf("export topic = %d evidence / %d tenants / %d departments",
			export.EvidenceCount, export.TenantCount, export.DepartmentCount)
	}
	if export.RepresentativeQuestion == "" || len(export.Variants) < 5 {
		t.Fatalf("representative question or variants were not preserved")
	}

	beforeID := export.ID
	result, err := store.Ingest(EvidenceInput{
		Tenant: "第五租户", Department: "客服中心", Channel: "电话记录",
		Session: "cross-tenant-session", Question: "Excel 报表一直导不出来",
		AskedAt: now.Add(-time.Hour), Actor: "测试",
	}, now)
	if err != nil {
		t.Fatalf("ingest merged evidence: %v", err)
	}
	if result.Created || result.Topic.ID != beforeID {
		t.Fatalf("expected merge into %s, got created=%v topic=%s", beforeID, result.Created, result.Topic.ID)
	}

	after, err := store.Report("quarter", "all", now)
	if err != nil {
		t.Fatalf("report after ingest: %v", err)
	}
	if after.Totals.UniqueCount != 11 {
		t.Fatalf("unique topic count changed after duplicate evidence: %d", after.Totals.UniqueCount)
	}
	if after.Totals.EvidenceCount != 60 {
		t.Fatalf("evidence count = %d, want 60", after.Totals.EvidenceCount)
	}
	merged := findTopicBySignature(after, "intent:export-report")
	foundTenant := false
	for _, source := range merged.Sources {
		if source.Tenant == "第五租户" {
			foundTenant = true
		}
	}
	if !foundTenant {
		t.Fatal("new tenant source was not preserved")
	}
}

func TestIgnoredTopicReopensOnNewEvidence(t *testing.T) {
	now := testNow()
	store := newTestStore(t, now)
	report, err := store.Report("week", "all", now)
	if err != nil {
		t.Fatalf("report: %v", err)
	}
	ignored := findTopicBySignature(report, "intent:subscription")
	if ignored == nil || ignored.Status != statusIgnored {
		t.Fatalf("subscription topic should be ignored, got %#v", ignored)
	}
	if ignored.ReopenCount != 0 {
		t.Fatalf("unexpected initial reopen count: %d", ignored.ReopenCount)
	}

	result, err := store.Ingest(EvidenceInput{
		Tenant: "远山教育", Department: "客服中心", Channel: "客户群",
		Session: "reopen-session", Question: "自动续费怎么取消？",
		AskedAt: now.Add(-time.Minute), Actor: "客服主管",
	}, now)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	if result.Topic.ID != ignored.ID || !result.Reopened || result.Topic.Status != statusOpen {
		t.Fatalf("topic did not reopen: %#v", result)
	}
	if result.Topic.ReopenCount != 1 {
		t.Fatalf("reopen count = %d, want 1", result.Topic.ReopenCount)
	}

	after, err := store.Report("week", "all", now)
	if err != nil {
		t.Fatalf("report after reopen: %v", err)
	}
	topic := findTopicBySignature(after, "intent:subscription")
	if topic.Status != statusOpen || topic.ReopenCount != 1 {
		t.Fatalf("report retained old status: %#v", topic)
	}
	foundEvent := false
	for _, event := range topic.Events {
		if event.Type == "reopened" && event.EvidenceID == result.Evidence.ID {
			foundEvent = true
		}
	}
	if !foundEvent {
		t.Fatal("automatic reopen audit event missing")
	}

	reloaded, err := OpenStore(store.path, store.model)
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	if reloaded.data.Topics[0].ID == "" {
		t.Fatal("reloaded store has no topics")
	}
	var persisted Topic
	for _, item := range reloaded.data.Topics {
		if item.ID == ignored.ID {
			persisted = item
		}
	}
	if persisted.Status != statusOpen || persisted.ReopenCount != 1 {
		t.Fatalf("reopen state was not persisted: %#v", persisted)
	}
}

func TestSnapshotFreezesHistoricalCounts(t *testing.T) {
	now := testNow()
	store := newTestStore(t, now)
	snapshot, err := store.Archive("week", "all", now)
	if err != nil {
		t.Fatalf("archive: %v", err)
	}
	beforeUnique, beforeEvidence := snapshot.UniqueCount, snapshot.EvidenceCount
	if beforeUnique == 0 || beforeEvidence == 0 {
		t.Fatalf("empty snapshot: %#v", snapshot)
	}

	_, err = store.Ingest(EvidenceInput{
		Tenant: "新租户", Department: "售后支持", Channel: "客服工单",
		Session: "snapshot-change", Question: "如何导出月报？",
		AskedAt: now.Add(-2 * time.Minute), Actor: "测试",
	}, now)
	if err != nil {
		t.Fatalf("ingest after archive: %v", err)
	}
	frozen, err := store.Snapshot(snapshot.ID)
	if err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	if frozen.UniqueCount != beforeUnique || frozen.EvidenceCount != beforeEvidence {
		t.Fatalf("snapshot changed after new evidence: %#v", frozen)
	}
	current, err := store.Report("week", "all", now)
	if err != nil {
		t.Fatalf("current report: %v", err)
	}
	if current.Totals.EvidenceCount != beforeEvidence+1 {
		t.Fatalf("current evidence = %d, want %d", current.Totals.EvidenceCount, beforeEvidence+1)
	}
}

func TestRoleScopeChangesCountsWithoutDuplicates(t *testing.T) {
	now := testNow()
	store := newTestStore(t, now)
	all, err := store.Report("week", "all", now)
	if err != nil {
		t.Fatalf("all report: %v", err)
	}
	service, err := store.Report("week", "service", now)
	if err != nil {
		t.Fatalf("service report: %v", err)
	}
	if service.Totals.UniqueCount >= all.Totals.UniqueCount {
		t.Fatalf("service unique count %d should be lower than all %d",
			service.Totals.UniqueCount, all.Totals.UniqueCount)
	}
	if service.Totals.DepartmentCount != 2 {
		t.Fatalf("service departments = %d, want 2", service.Totals.DepartmentCount)
	}
	if service.Totals.EvidenceCount > all.Totals.EvidenceCount {
		t.Fatal("role scope duplicated evidence")
	}
}
