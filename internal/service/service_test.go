package service

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"socialcopy/internal/domain"
	"socialcopy/internal/mockgen"
	"socialcopy/internal/rules"
	"socialcopy/internal/store"
)

func testService(t *testing.T) (*Service, string) {
	t.Helper()
	book, err := rules.Load(filepath.Join("..", "..", "data", "rules.json"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "campaigns.json")
	storage, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return New(storage, book), path
}

func createCampaign(t *testing.T, svc *Service) domain.Campaign {
	t.Helper()
	campaign, err := svc.Create(CreateInput{
		Title: "测试轻量计划",
		Brief: "三条内容角度必须不同。",
		Facts: mockgen.DefaultFacts(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return campaign
}

func TestCreateGeneratesThreeValidDistinctVariants(t *testing.T) {
	svc, _ := testService(t)
	campaign := createCampaign(t, svc)

	if len(campaign.Variants) != 3 {
		t.Fatalf("got %d variants, want 3", len(campaign.Variants))
	}
	if !campaign.AngleReview.Valid {
		t.Fatalf("angle review invalid: %+v", campaign.AngleReview)
	}
	channels := map[string]bool{}
	angles := map[string]bool{}
	for _, variant := range campaign.Variants {
		if !variant.Check.Valid {
			t.Errorf("%s not valid: %+v", variant.Channel, variant.Check.Issues)
		}
		if variant.RulesVersion != "2026-12-01.1" {
			t.Errorf("%s uses rule version %s", variant.Channel, variant.RulesVersion)
		}
		channels[variant.Channel] = true
		angles[variant.Angle.ID] = true
	}
	if len(channels) != 3 || len(angles) != 3 {
		t.Fatalf("channels=%v angles=%v", channels, angles)
	}
}

func TestUpdateChannelPreservesFactsAndOtherVariants(t *testing.T) {
	svc, path := testService(t)
	before := createCampaign(t, svc)
	oldOther := map[string]domain.Variant{}
	for _, variant := range before.Variants {
		if variant.Channel != "xiaohongshu" {
			oldOther[variant.Channel] = variant
		}
	}

	after, err := svc.UpdateChannel(before.ID, "xiaohongshu", UpdateInput{
		Content:          "只改小红书：早八出门少带一个杯子的负担。",
		ExpectedRevision: before.Revision,
	})
	if err != nil {
		t.Fatal(err)
	}
	if after.Revision != before.Revision+1 {
		t.Fatalf("revision = %d, want %d", after.Revision, before.Revision+1)
	}
	if !reflect.DeepEqual(after.Facts, before.Facts) {
		t.Fatal("shared facts changed after channel update")
	}
	for _, variant := range after.Variants {
		if variant.Channel == "xiaohongshu" {
			if variant.Content != "只改小红书：早八出门少带一个杯子的负担。" {
				t.Fatalf("target variant not updated: %q", variant.Content)
			}
			if variant.RulesVersion != "2026-12-01.1" {
				t.Fatalf("target rule version changed to %s", variant.RulesVersion)
			}
			continue
		}
		if !reflect.DeepEqual(variant, oldOther[variant.Channel]) {
			t.Fatalf("%s changed after updating another channel", variant.Channel)
		}
	}

	reloaded, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	persisted, err := reloaded.Get(before.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(persisted.Facts, before.Facts) {
		t.Fatal("facts did not persist unchanged")
	}
}

func TestUpdateChannelReturnsRuleIssues(t *testing.T) {
	svc, _ := testService(t)
	campaign := createCampaign(t, svc)
	updated, err := svc.UpdateChannel(campaign.ID, "weibo", UpdateInput{
		Content:          "这是一条没有链接且使用绝对化表述的微博文案。",
		ExpectedRevision: campaign.Revision,
	})
	if err != nil {
		t.Fatal(err)
	}
	var issues []string
	for _, variant := range updated.Variants {
		if variant.Channel != "weibo" {
			continue
		}
		for _, issue := range variant.Check.Issues {
			issues = append(issues, issue.Message)
		}
	}
	joined := strings.Join(issues, " ")
	if !strings.Contains(joined, "必须包含 1 个链接") {
		t.Fatalf("missing link issue: %s", joined)
	}
	if !strings.Contains(joined, "禁用表述") {
		t.Fatalf("missing forbidden phrase issue: %s", joined)
	}
}

func TestUpdateChannelRejectsStaleRevision(t *testing.T) {
	svc, _ := testService(t)
	campaign := createCampaign(t, svc)
	_, err := svc.UpdateChannel(campaign.ID, "wechat", UpdateInput{
		Content:          "第一次更新。",
		ExpectedRevision: campaign.Revision,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.UpdateChannel(campaign.ID, "wechat", UpdateInput{
		Content:          "使用旧修订号覆盖。",
		ExpectedRevision: campaign.Revision,
	})
	if !errors.Is(err, store.ErrConflict) {
		t.Fatalf("got %v, want ErrConflict", err)
	}
}

func TestCreateRejectsMissingSharedFact(t *testing.T) {
	svc, _ := testService(t)
	_, err := svc.Create(CreateInput{
		Title: "缺少事实",
		Facts: mockgen.DefaultFacts()[:3],
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("got %v, want ErrInvalidInput", err)
	}
}
