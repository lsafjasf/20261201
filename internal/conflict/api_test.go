package conflict

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIStateActionAndSourceUpdate(t *testing.T) {
	service, _ := seededService(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := httptest.NewServer(NewHandler(service, t.TempDir(), logger))
	defer server.Close()

	var snapshot Snapshot
	getJSON(t, server.URL+"/api/state", &snapshot)
	if snapshot.Stats.Active != 2 || len(snapshot.Conflicts) != 4 {
		t.Fatalf("unexpected state: active=%d conflicts=%d", snapshot.Stats.Active, len(snapshot.Conflicts))
	}

	response := postJSON(t, server.URL+"/api/conflicts/cf-remote/actions", `{
		"action": "confirm",
		"note": "经复核，两套规则均有效。"
	}`)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("action status = %d", response.StatusCode)
	}
	var conflict Conflict
	decodeResponse(t, response, &conflict)
	if conflict.Status != StatusConfirmed || len(conflict.History) != 2 {
		t.Fatalf("unexpected conflict: %+v", conflict)
	}

	response = postJSON(t, server.URL+"/api/documents/doc-tech-remote/versions", `{
		"topic": "远程办公额度",
		"source": "技术中心",
		"authority": 4,
		"text": "技术中心成员每周可远程办公 3 天，按周批量审批。",
		"note": "更新试行方案。"
	}`)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("update status = %d", response.StatusCode)
	}
	var update DocumentUpdateResult
	decodeResponse(t, response, &update)
	if update.Check.Reopened != 1 || update.Document.CurrentVersion != 3 {
		t.Fatalf("unexpected update: %+v", update)
	}

	var after Snapshot
	getJSON(t, server.URL+"/api/state", &after)
	remote := conflictByID(after.Conflicts, "cf-remote")
	if remote == nil || remote.Status != StatusReopened || len(remote.History) != 3 {
		t.Fatalf("unexpected reopened conflict: %+v", remote)
	}
}

func TestAPIRejectsUnknownFieldsAndUnknownConflict(t *testing.T) {
	service, _ := seededService(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := httptest.NewServer(NewHandler(service, t.TempDir(), logger))
	defer server.Close()

	response := postJSON(t, server.URL+"/api/conflicts/cf-remote/actions", `{
		"action": "confirm",
		"note": "",
		"winner": "left"
	}`)
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown field status = %d, want 400", response.StatusCode)
	}
	response.Body.Close()

	response = postJSON(t, server.URL+"/api/conflicts/missing/actions", `{"action":"confirm"}`)
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("missing conflict status = %d, want 404", response.StatusCode)
	}
	response.Body.Close()
}

func getJSON(t *testing.T, url string, destination any) {
	t.Helper()
	response, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET %s status = %d", url, response.StatusCode)
	}
	decodeResponse(t, response, destination)
}

func postJSON(t *testing.T, url, body string) *http.Response {
	t.Helper()
	response, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	return response
}

func decodeResponse(t *testing.T, response *http.Response, destination any) {
	t.Helper()
	defer response.Body.Close()
	if err := json.NewDecoder(response.Body).Decode(destination); err != nil {
		t.Fatalf("decode response: %v", err)
	}
}
