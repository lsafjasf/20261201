package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestHTTPServer(t *testing.T) (*httptest.Server, *Store, time.Time) {
	t.Helper()
	now := testNow()
	store := newTestStore(t, now)
	server := NewServer(store, "web")
	server.now = func() time.Time { return now }
	return httptest.NewServer(server.Handler()), store, now
}

func TestReportAndExportAPI(t *testing.T) {
	server, _, _ := newTestHTTPServer(t)
	defer server.Close()

	response, err := http.Get(server.URL + "/api/report?period=week&role=service")
	if err != nil {
		t.Fatalf("get report: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("report status %d", response.StatusCode)
	}
	var report Report
	if err := json.NewDecoder(response.Body).Decode(&report); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	if report.Role.Key != "service" || report.Totals.UniqueCount == 0 {
		t.Fatalf("unexpected report: role=%s topics=%d", report.Role.Key, report.Totals.UniqueCount)
	}
	if report.Totals.DepartmentCount != 2 {
		t.Fatalf("service report departments = %d", report.Totals.DepartmentCount)
	}
	if len(report.History) == 0 {
		t.Fatal("report history is empty")
	}

	exportResponse, err := http.Get(server.URL + "/api/export?format=csv&period=week&role=service")
	if err != nil {
		t.Fatalf("export csv: %v", err)
	}
	defer exportResponse.Body.Close()
	body, err := io.ReadAll(exportResponse.Body)
	if err != nil {
		t.Fatalf("read csv: %v", err)
	}
	csvText := string(body)
	if !strings.HasPrefix(csvText, "\ufeff") {
		t.Fatal("CSV must include a UTF-8 BOM")
	}
	for _, expected := range []string{"唯一主题", "代表问法", "如何导出报表", "云帆零售"} {
		if !strings.Contains(csvText, expected) {
			t.Errorf("CSV missing %q", expected)
		}
	}
	if disposition := exportResponse.Header.Get("Content-Disposition"); !strings.Contains(disposition, "filename*=") {
		t.Fatalf("missing UTF-8 filename: %s", disposition)
	}
}

func TestEvidenceEndpointReopensIgnoredTopic(t *testing.T) {
	server, _, _ := newTestHTTPServer(t)
	defer server.Close()

	reportResponse, err := http.Get(server.URL + "/api/report?period=week&role=all")
	if err != nil {
		t.Fatalf("get report: %v", err)
	}
	var before Report
	_ = json.NewDecoder(reportResponse.Body).Decode(&before)
	_ = reportResponse.Body.Close()
	var ignored *TopicView
	for i := range before.Topics {
		if before.Topics[i].Status == statusIgnored {
			ignored = &before.Topics[i]
			break
		}
	}
	if ignored == nil {
		t.Fatal("seed has no ignored topic in the week report")
	}

	payload := `{"tenant":"远山教育","department":"客服中心","channel":"客户群","question":"自动续费怎么取消？","actor":"客服主管"}`
	response, err := http.Post(server.URL+"/api/evidence", "application/json", strings.NewReader(payload))
	if err != nil {
		t.Fatalf("post evidence: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("evidence status = %d", response.StatusCode)
	}
	var result IngestResult
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatalf("decode ingest: %v", err)
	}
	if !result.Reopened || result.Topic.Status != statusOpen {
		t.Fatalf("ignored topic did not reopen: %#v", result)
	}
	if result.Topic.ID != ignored.ID {
		t.Fatalf("new evidence created a duplicate topic: %s vs %s", result.Topic.ID, ignored.ID)
	}

	afterResponse, err := http.Get(server.URL + "/api/report?period=week&role=all")
	if err != nil {
		t.Fatalf("refresh report: %v", err)
	}
	defer afterResponse.Body.Close()
	var after Report
	_ = json.NewDecoder(afterResponse.Body).Decode(&after)
	if after.Totals.UniqueCount != before.Totals.UniqueCount {
		t.Fatalf("duplicate topic counted: before=%d after=%d", before.Totals.UniqueCount, after.Totals.UniqueCount)
	}
}

func TestSnapshotExportAndMockEndpoint(t *testing.T) {
	server, _, _ := newTestHTTPServer(t)
	defer server.Close()

	archiveResponse, err := http.Post(server.URL+"/api/snapshots", "application/json",
		strings.NewReader(`{"period":"week","role":"product"}`))
	if err != nil {
		t.Fatalf("archive snapshot: %v", err)
	}
	var snapshot Snapshot
	_ = json.NewDecoder(archiveResponse.Body).Decode(&snapshot)
	_ = archiveResponse.Body.Close()
	if snapshot.ID == "" || snapshot.Role != "product" {
		t.Fatalf("bad snapshot: %#v", snapshot)
	}

	exportResponse, err := http.Get(server.URL + "/api/export?format=json&snapshot=" + snapshot.ID)
	if err != nil {
		t.Fatalf("snapshot export: %v", err)
	}
	defer exportResponse.Body.Close()
	var payload map[string]any
	if err := json.NewDecoder(exportResponse.Body).Decode(&payload); err != nil {
		t.Fatalf("decode snapshot export: %v", err)
	}
	if payload["kind"] != "knowledge-gap-report" || payload["snapshot"] == nil {
		t.Fatalf("unexpected snapshot export: %#v", payload["kind"])
	}

	classifyResponse, err := http.Post(server.URL+"/api/mock/classify", "application/json",
		strings.NewReader(`{"question":"报表下载入口在哪"}`))
	if err != nil {
		t.Fatalf("classify: %v", err)
	}
	defer classifyResponse.Body.Close()
	var classified map[string]any
	_ = json.NewDecoder(classifyResponse.Body).Decode(&classified)
	classification := classified["classification"].(map[string]any)
	if classification["signature"] != "intent:export-report" {
		t.Fatalf("mock classification = %#v", classification["signature"])
	}
}
