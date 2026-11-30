package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"callnotes/internal/domain"
	"callnotes/internal/store"
)

func TestFieldEditLockAndVersionUpdate(t *testing.T) {
	server := newTestServer(t)
	defer server.Close()

	call := getCall(t, server.URL, "call-hualing-01")
	needs := findField(t, call, domain.FieldNeeds)
	budget := findField(t, call, domain.FieldBudget)
	if needs.Locked {
		t.Fatal("needs should start unlocked")
	}
	if !budget.Locked || budget.Source != domain.SourceManual {
		t.Fatal("seeded budget should be manual and locked")
	}
	originalBudget := budget.Value

	manualNeeds := "人工确认：需要多门店自动汇总与区域导出"
	updated := postJSON[domain.Call](t, http.MethodPatch,
		server.URL+"/api/calls/call-hualing-01/fields/needs",
		map[string]string{"value": manualNeeds})
	needs = findField(t, updated, domain.FieldNeeds)
	if needs.Source != domain.SourceManual || needs.Value != manualNeeds || needs.Evidence == nil {
		t.Fatalf("manual edit not recorded correctly: %#v", needs)
	}

	updated = postJSON[domain.Call](t, http.MethodPut,
		server.URL+"/api/calls/call-hualing-01/fields/needs/lock",
		map[string]bool{"locked": true})
	if !findField(t, updated, domain.FieldNeeds).Locked {
		t.Fatal("needs should be locked")
	}

	newTranscript := `[00:03] 销售：周总，我们按新版转写再核对一次。
[00:10] 客户：现在门店增加到 40 家，希望继续自动汇总。
[00:20] 客户：不过还是担心审批周期，流程可能比较复杂。
[00:30] 客户：预算这边调整到 20 万元。
[00:40] 客户：计划明年 1 月 15 日上线。
[00:50] 销售：我后天发送新版方案，下周二安排评审。`
	result := postJSON[newVersionResponse](t, http.MethodPost,
		server.URL+"/api/calls/call-hualing-01/versions",
		map[string]string{"filename": "华岭零售-对账需求-v3.txt", "text": newTranscript})
	if result.Call.CurrentVersion != 3 {
		t.Fatalf("current version = %d, want 3", result.Call.CurrentVersion)
	}
	if result.Preserved != 2 {
		t.Fatalf("preserved = %d, want 2", result.Preserved)
	}
	if result.Updated != 3 {
		t.Fatalf("updated = %d, want 3", result.Updated)
	}
	if findField(t, result.Call, domain.FieldNeeds).Value != manualNeeds {
		t.Fatal("locked manual needs were overwritten")
	}
	if findField(t, result.Call, domain.FieldBudget).Value != originalBudget {
		t.Fatal("locked budget was overwritten")
	}
	timeline := findField(t, result.Call, domain.FieldTimeline)
	if !strings.Contains(timeline.Value, "明年 1 月 15 日") {
		t.Fatalf("unlocked timeline was not refreshed: %q", timeline.Value)
	}
	if timeline.Evidence == nil || timeline.Evidence.Version != 3 {
		t.Fatal("updated timeline evidence should point to v3")
	}
	if result.Call.Audit[len(result.Call.Audit)-1].Version != 3 {
		t.Fatal("version audit entry missing")
	}

	historical := getJSON[struct {
		Hits []store.SearchHit `json:"hits"`
	}](t, server.URL+"/api/search?q=32%20%E5%AE%B6%E9%97%A8%E5%BA%97")
	if len(historical.Hits) != 1 || historical.Hits[0].Kind != "field" || historical.Hits[0].Version != 2 {
		t.Fatalf("historical evidence should be searchable with its source version: %#v", historical.Hits)
	}
}

func TestSearchAcrossFieldsAndTranscript(t *testing.T) {
	server := newTestServer(t)
	defer server.Close()

	payload := getJSON[struct {
		Hits []store.SearchHit `json:"hits"`
	}](t, server.URL+"/api/search?q=15%20%E4%B8%87%E5%85%83")
	if len(payload.Hits) < 2 {
		t.Fatalf("expected field and transcript hits, got %#v", payload.Hits)
	}
	kinds := map[string]bool{}
	for _, hit := range payload.Hits {
		kinds[hit.Kind] = true
	}
	if !kinds["field"] || !kinds["transcript"] {
		t.Fatalf("search should cover both sources: %#v", payload.Hits)
	}
}

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	dataStore, err := store.New(filepath.Join(t.TempDir(), "calls.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := dataStore.Seed(store.DemoCalls()); err != nil {
		t.Fatal(err)
	}
	return httptest.NewServer(New(dataStore, http.NotFoundHandler()).Handler())
}

func getCall(t *testing.T, baseURL, id string) domain.Call {
	t.Helper()
	return getJSON[domain.Call](t, baseURL+"/api/calls/"+id)
}

func findField(t *testing.T, call domain.Call, key domain.FieldKey) domain.Field {
	t.Helper()
	for _, field := range call.Fields {
		if field.Key == key {
			return field
		}
	}
	t.Fatalf("field %s not found", key)
	return domain.Field{}
}

func getJSON[T any](t *testing.T, url string) T {
	t.Helper()
	response, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	return decodeResponse[T](t, response)
}

func postJSON[T any](t *testing.T, method, url string, body any) T {
	t.Helper()
	content, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(method, url, bytes.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	return decodeResponse[T](t, response)
}

func decodeResponse[T any](t *testing.T, response *http.Response) T {
	t.Helper()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode >= 300 {
		t.Fatalf("%s: %s", response.Status, content)
	}
	var result T
	if err := json.Unmarshal(content, &result); err != nil {
		t.Fatalf("decode response: %v\n%s", err, content)
	}
	return result
}
