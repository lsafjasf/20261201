package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"eventprep/internal/assistant"
	"eventprep/internal/domain"
	"eventprep/internal/store"
)

func TestAPIEnforcesExplicitScheduleConfirmation(t *testing.T) {
	runStore, err := store.Open(filepath.Join(t.TempDir(), "runs.json"))
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	service := assistant.NewService(runStore, []domain.Room{
		{ID: "room-a", Name: "测试厅", Capacity: 40, Location: "1F", Price: 3000, Layout: "剧院式"},
	}, []domain.MaterialSpec{
		{ID: "backdrop", Name: "背景板", Category: "视觉", Unit: "套", UnitPrice: 900, QuantityMode: "fixed", FixedQuantity: 1, Essential: true},
	})
	server := httptest.NewServer(New(service))
	defer server.Close()

	created := postJSON(t, server.URL+"/api/runs", `{"theme":"API 测试发布会","date":"2026-12-22","budget":10000}`)
	if created.status != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", created.status, created.body)
	}
	var run domain.Run
	decodeResponse(t, created.body, &run)
	if run.Status != domain.RunAwaitingConfirmation {
		t.Fatalf("created status = %q", run.Status)
	}

	rejected := postJSON(t, server.URL+"/api/runs/"+run.ID+"/confirm", `{}`)
	if rejected.status != http.StatusBadRequest {
		t.Fatalf("unconfirmed status = %d, body = %s", rejected.status, rejected.body)
	}
	unchanged, err := service.GetRun(run.ID)
	if err != nil {
		t.Fatalf("GetRun() error = %v", err)
	}
	if unchanged.Schedule != nil {
		t.Fatal("schedule was created without explicit confirmation")
	}

	confirmed := postJSON(t, server.URL+"/api/runs/"+run.ID+"/confirm", `{"confirmed":true}`)
	if confirmed.status != http.StatusOK {
		t.Fatalf("confirm status = %d, body = %s", confirmed.status, confirmed.body)
	}
	var completed domain.Run
	decodeResponse(t, confirmed.body, &completed)
	if completed.Status != domain.RunCompleted || completed.Schedule == nil {
		t.Fatalf("completed run = status %q, schedule %v", completed.Status, completed.Schedule)
	}
}

type apiResult struct {
	status int
	body   []byte
}

func postJSON(t *testing.T, url, body string) apiResult {
	t.Helper()
	response, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return apiResult{status: response.StatusCode, body: raw}
}

func decodeResponse(t *testing.T, raw []byte, target any) {
	t.Helper()
	if err := json.Unmarshal(raw, target); err != nil {
		t.Fatalf("decode response %q: %v", raw, err)
	}
}
