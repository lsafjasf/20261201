package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"reviewloop/internal/httpapi"
	"reviewloop/internal/review"
)

type testTask struct {
	review.Task
	Summary review.Summary `json:"summary"`
}

type taskEnvelope struct {
	Task testTask `json:"task"`
}

type taskListEnvelope struct {
	Tasks []testTask `json:"tasks"`
}

type patchEnvelope struct {
	Task    testTask       `json:"task"`
	Finding review.Finding `json:"finding"`
}

type testReviewer struct{}

func (testReviewer) Review(_ context.Context, _ review.Task) ([]review.Finding, error) {
	return []review.Finding{
		{File: "b/service.go", Line: 21, Severity: "high", Title: "duplicate write", Description: "write twice"},
		{File: "a/handler.go", Line: 9, Severity: "medium", Title: "missing limit", Description: "limit body"},
	}, nil
}

func TestReviewFlowPersistsDecisions(t *testing.T) {
	t.Parallel()

	dataFile := filepath.Join(t.TempDir(), "reviews.json")
	store, err := review.NewStore(dataFile)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	worker := review.NewWorker(store, testReviewer{}, logger)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go worker.Run(ctx)

	handler, err := httpapi.NewServer(store, worker, staticFS(), logger)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	var created taskEnvelope
	postJSON(t, server.Client(), server.URL+"/api/tasks", map[string]string{
		"repository": "acme/payments",
		"branch":     "feature/retry",
		"baseline":   "main",
	}, http.StatusAccepted, &created)
	if created.Task.ID == "" || created.Task.Status != review.StatusQueued {
		t.Fatalf("unexpected created task: %+v", created.Task)
	}

	completed := waitForCompleted(t, server.Client(), server.URL, created.Task.ID)
	if len(completed.Findings) != 2 {
		t.Fatalf("findings = %d, want 2", len(completed.Findings))
	}
	if completed.Summary.Pending != 2 {
		t.Fatalf("pending = %d, want 2", completed.Summary.Pending)
	}
	for _, finding := range completed.Findings {
		if finding.Line < 1 || finding.File == "" || finding.Decision != review.DecisionPending {
			t.Fatalf("invalid completed finding: %+v", finding)
		}
	}

	first := completed.Findings[0]
	var accepted patchEnvelope
	patchJSON(
		t,
		server.Client(),
		server.URL+"/api/tasks/"+completed.ID+"/findings/"+first.ID,
		map[string]string{"decision": "accepted"},
		http.StatusOK,
		&accepted,
	)
	if accepted.Finding.Decision != review.DecisionAccepted {
		t.Fatalf("finding decision = %q, want accepted", accepted.Finding.Decision)
	}
	if accepted.Task.Summary.Accepted != 1 || accepted.Task.Summary.Pending != 1 {
		t.Fatalf("unexpected summary after accept: %+v", accepted.Task.Summary)
	}

	second := completed.Findings[1]
	var ignored patchEnvelope
	patchJSON(
		t,
		server.Client(),
		server.URL+"/api/tasks/"+completed.ID+"/findings/"+second.ID,
		map[string]string{"decision": "ignored"},
		http.StatusOK,
		&ignored,
	)
	if ignored.Task.Summary.Accepted != 1 || ignored.Task.Summary.Ignored != 1 {
		t.Fatalf("unexpected final summary: %+v", ignored.Task.Summary)
	}

	reloaded, err := review.NewStore(dataFile)
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	persisted, err := reloaded.GetTask(completed.ID)
	if err != nil {
		t.Fatalf("GetTask after reload: %v", err)
	}
	if summary := persisted.Summary(); summary.Accepted != 1 || summary.Ignored != 1 || summary.Pending != 0 {
		t.Fatalf("persisted summary = %+v", summary)
	}

	reloadedHandler, err := httpapi.NewServer(reloaded, worker, staticFS(), logger)
	if err != nil {
		t.Fatalf("NewServer after reload: %v", err)
	}
	reloadedServer := httptest.NewServer(reloadedHandler)
	t.Cleanup(reloadedServer.Close)

	var listed taskListEnvelope
	getJSON(t, reloadedServer.Client(), reloadedServer.URL+"/api/tasks", http.StatusOK, &listed)
	if len(listed.Tasks) != 1 || listed.Tasks[0].Summary.Accepted != 1 || listed.Tasks[0].Summary.Ignored != 1 {
		t.Fatalf("unexpected task list after reload: %+v", listed.Tasks)
	}
}

func TestAPIValidation(t *testing.T) {
	t.Parallel()

	store, err := review.NewStore(filepath.Join(t.TempDir(), "reviews.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	worker := review.NewWorker(store, testReviewer{}, logger)
	handler, err := httpapi.NewServer(store, worker, staticFS(), logger)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	postJSON(t, server.Client(), server.URL+"/api/tasks", map[string]string{
		"repository": "acme/app",
	}, http.StatusBadRequest, nil)

	var payload map[string]any
	getJSON(t, server.Client(), server.URL+"/api/tasks/missing", http.StatusNotFound, &payload)
	if payload["error"] == nil {
		t.Fatalf("missing error response: %+v", payload)
	}

	var health map[string]string
	getJSON(t, server.Client(), server.URL+"/api/health", http.StatusOK, &health)
	if health["status"] != "ok" {
		t.Fatalf("health response = %+v", health)
	}

	page, err := server.Client().Get(server.URL + "/")
	if err != nil {
		t.Fatalf("GET index: %v", err)
	}
	defer page.Body.Close()
	body, _ := io.ReadAll(page.Body)
	if page.StatusCode != http.StatusOK || !bytes.Contains(body, []byte("ReviewLoop")) {
		t.Fatalf("unexpected index response: status=%d body=%q", page.StatusCode, body)
	}
	if page.Header.Get("Content-Security-Policy") == "" {
		t.Fatal("missing Content-Security-Policy header")
	}
}

func waitForCompleted(t *testing.T, client *http.Client, baseURL, taskID string) testTask {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		var payload taskEnvelope
		getJSON(t, client, baseURL+"/api/tasks/"+taskID, http.StatusOK, &payload)
		switch payload.Task.Status {
		case review.StatusCompleted:
			return payload.Task
		case review.StatusFailed:
			t.Fatalf("task failed: %s", payload.Task.Error)
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("task %s did not complete before deadline", taskID)
	return testTask{}
}

func postJSON(t *testing.T, client *http.Client, url string, body any, wantStatus int, target any) {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	request, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	doJSON(t, client, request, wantStatus, target)
}

func patchJSON(t *testing.T, client *http.Client, url string, body any, wantStatus int, target any) {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	request, err := http.NewRequest(http.MethodPatch, url, bytes.NewReader(data))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	doJSON(t, client, request, wantStatus, target)
}

func getJSON(t *testing.T, client *http.Client, url string, wantStatus int, target any) {
	t.Helper()
	response, err := client.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	doJSONResponse(t, response, wantStatus, target)
}

func doJSON(t *testing.T, client *http.Client, request *http.Request, wantStatus int, target any) {
	t.Helper()
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", request.Method, request.URL, err)
	}
	doJSONResponse(t, response, wantStatus, target)
}

func doJSONResponse(t *testing.T, response *http.Response, wantStatus int, target any) {
	t.Helper()
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	if response.StatusCode != wantStatus {
		t.Fatalf("status = %d, want %d; body=%s", response.StatusCode, wantStatus, body)
	}
	if target != nil {
		if err := json.Unmarshal(body, target); err != nil {
			t.Fatalf("decode response %q: %v", body, err)
		}
	}
}

func staticFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html": &fstest.MapFile{
			Data: []byte("<!doctype html><title>ReviewLoop</title>"),
		},
	}
}
