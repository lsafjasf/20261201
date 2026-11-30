package main

import (
	"path/filepath"
	"testing"
	"time"
)

func TestStoreCoreWorkflow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	initial := store.Dashboard(time.Now().AddDate(0, 0, -90), time.Now())
	if initial.Stats.Total != len(seedComplaints) {
		t.Fatalf("expected %d seed complaints, got %d", len(seedComplaints), initial.Stats.Total)
	}
	if initial.Stats.Topics < 3 {
		t.Fatalf("expected seeded topics, got %d", initial.Stats.Topics)
	}

	result, err := store.ImportComplaints([]ParsedComplaint{
		{Customer: "测试甲", Channel: "电话", Content: "退款申请十天仍未到账，客服没有回应", OccurredAt: time.Now()},
		{Customer: "测试乙", Channel: "小程序", Content: "台灯外壳开裂，表面有明显划痕", OccurredAt: time.Now()},
		{Customer: "测试丙", Channel: "门店", Content: "门店停车位不足，入口指引不清楚", OccurredAt: time.Now()},
	}, "core-test.csv")
	if err != nil {
		t.Fatal(err)
	}
	if result.Added != 3 {
		t.Fatalf("expected 3 imports, got %d", result.Added)
	}

	dashboard := store.Dashboard(time.Now().AddDate(0, 0, -90), time.Now())
	if dashboard.Stats.Total != len(seedComplaints)+3 {
		t.Fatalf("expected imports in dashboard, got %d", dashboard.Stats.Total)
	}
	productBefore := categoryCount(dashboard, categoryProduct)
	processBefore := categoryCount(dashboard, categoryProcess)

	var productTopic TopicView
	for _, topic := range dashboard.Topics {
		if topic.Category == categoryProduct {
			productTopic = topic
			break
		}
	}
	if productTopic.ID == "" {
		t.Fatal("no product topic found")
	}
	if _, err := store.UpdateTopic(productTopic.ID, "已校准产品主题", categoryProcess); err != nil {
		t.Fatal(err)
	}
	dashboard = store.Dashboard(time.Now().AddDate(0, 0, -90), time.Now())
	if got := categoryCount(dashboard, categoryProduct); got != productBefore-productTopic.Count {
		t.Fatalf("product category not updated: got %d, want %d", got, productBefore-productTopic.Count)
	}
	if got := categoryCount(dashboard, categoryProcess); got != processBefore+productTopic.Count {
		t.Fatalf("process category not updated: got %d, want %d", got, processBefore+productTopic.Count)
	}

	var targets []TopicView
	for _, topic := range dashboard.Topics {
		if topic.Category == categoryProcess && topic.ID != productTopic.ID {
			targets = append(targets, topic)
		}
		if len(targets) == 2 {
			break
		}
	}
	if len(targets) != 2 {
		t.Fatal("expected two process topics to merge")
	}
	merged, err := store.MergeTopics([]string{targets[0].ID, targets[1].ID}, "合并后的流程主题")
	if err != nil {
		t.Fatal(err)
	}
	if merged.Count != targets[0].Count+targets[1].Count {
		t.Fatalf("unexpected merged count: %d", merged.Count)
	}
	if _, err := store.AddNote(merged.ID, "已同步负责人跟进。", "林晓"); err != nil {
		t.Fatal(err)
	}

	reloaded, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	detail, ok := reloaded.TopicDetail(merged.ID, time.Now().AddDate(0, 0, -90), time.Now())
	if !ok {
		t.Fatal("merged topic not persisted")
	}
	if len(detail.Notes) != 1 || detail.Notes[0].Content != "已同步负责人跟进。" {
		t.Fatalf("note not persisted: %#v", detail.Notes)
	}
	if detail.Name != "合并后的流程主题" || detail.Count < 2 {
		t.Fatalf("unexpected persisted detail: %#v", detail)
	}
}

func categoryCount(dashboard DashboardResponse, category string) int {
	for _, item := range dashboard.Stats.Categories {
		if item.Key == category {
			return item.Count
		}
	}
	return 0
}
