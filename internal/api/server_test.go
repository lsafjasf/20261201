package api

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"socialcopy/internal/domain"
	"socialcopy/internal/mockgen"
	"socialcopy/internal/rules"
	"socialcopy/internal/service"
	"socialcopy/internal/store"
)

func testServer(t *testing.T) *httptest.Server {
	t.Helper()
	book, err := rules.Load(filepath.Join("..", "..", "data", "rules.json"))
	if err != nil {
		t.Fatal(err)
	}
	storage, err := store.Open(filepath.Join(t.TempDir(), "campaigns.json"))
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := New(service.New(storage, book), filepath.Join("..", "..", "web"), logger)
	return httptest.NewServer(handler)
}

func TestAPIWorkflow(t *testing.T) {
	server := testServer(t)
	defer server.Close()

	response, err := http.Get(server.URL + "/api/bootstrap")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("bootstrap status = %d", response.StatusCode)
	}
	var bootstrap struct {
		Campaigns []domain.CampaignSummary `json:"campaigns"`
		Rules     struct {
			Active domain.RuleVersion `json:"active"`
		} `json:"rules"`
	}
	if err := json.NewDecoder(response.Body).Decode(&bootstrap); err != nil {
		t.Fatal(err)
	}
	if bootstrap.Rules.Active.Version != "2026-12-01.1" {
		t.Fatalf("active rule = %s", bootstrap.Rules.Active.Version)
	}

	payload := service.CreateInput{
		Title: "接口测试项目",
		Brief: "验证创建、独立改写与导出。",
		Facts: mockgen.DefaultFacts(),
	}
	body, _ := json.Marshal(payload)
	response, err = http.Post(server.URL+"/api/campaigns", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		data, _ := io.ReadAll(response.Body)
		t.Fatalf("create status = %d: %s", response.StatusCode, data)
	}
	var campaign domain.Campaign
	if err := json.NewDecoder(response.Body).Decode(&campaign); err != nil {
		t.Fatal(err)
	}
	if len(campaign.Variants) != 3 {
		t.Fatalf("variants = %d", len(campaign.Variants))
	}

	updateBody, _ := json.Marshal(service.UpdateInput{
		Content:          "微信公众号的新版本，只改这一条。",
		ExpectedRevision: campaign.Revision,
	})
	request, _ := http.NewRequest(
		http.MethodPatch,
		server.URL+"/api/campaigns/"+campaign.ID+"/channels/wechat",
		bytes.NewReader(updateBody),
	)
	request.Header.Set("Content-Type", "application/json")
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(response.Body)
		t.Fatalf("update status = %d: %s", response.StatusCode, data)
	}
	var updated domain.Campaign
	if err := json.NewDecoder(response.Body).Decode(&updated); err != nil {
		t.Fatal(err)
	}
	if updated.Revision != campaign.Revision+1 {
		t.Fatalf("revision = %d", updated.Revision)
	}
	if updated.Variants[0].Content != campaign.Variants[0].Content {
		t.Fatal("updating wechat changed xiaohongshu")
	}
}

func TestRuleVersionExport(t *testing.T) {
	server := testServer(t)
	defer server.Close()

	response, err := http.Get(server.URL + "/api/rules/2026-12-01.1/export")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("export status = %d", response.StatusCode)
	}
	if disposition := response.Header.Get("Content-Disposition"); !strings.Contains(disposition, "channel-rules-2026-12-01.1.json") {
		t.Fatalf("content disposition = %q", disposition)
	}
	var version domain.RuleVersion
	if err := json.NewDecoder(response.Body).Decode(&version); err != nil {
		t.Fatal(err)
	}
	if version.Version != "2026-12-01.1" || version.Channels["weibo"].MaxLength != 140 {
		t.Fatalf("unexpected export: %+v", version)
	}
}
