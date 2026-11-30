package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

type apiStateEnvelope struct {
	State    StateResponse `json:"state"`
	Snapshot Snapshot      `json:"snapshot"`
	Result   SendResult    `json:"result"`
}

func callAPI(t *testing.T, client *http.Client, method, url string, payload any, target any) int {
	t.Helper()
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("request %s: %v", url, err)
	}
	defer response.Body.Close()
	if target != nil {
		if err := json.NewDecoder(response.Body).Decode(target); err != nil {
			t.Fatalf("decode response: %v", err)
		}
	}
	return response.StatusCode
}

func TestAPISimulatedResponseLossThenIdempotentRetry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.json")
	store, err := NewStore(path)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	api := NewAPI(NewService(store, NewMockModel()))
	server := httptest.NewServer(api.Routes())
	defer server.Close()

	var initial StateResponse
	if status := callAPI(t, server.Client(), "GET", server.URL+"/api/state", nil, &initial); status != 200 {
		t.Fatalf("GET state status = %d", status)
	}
	if initial.Ticket.ID != "T-2026-1842" || initial.Work.OpenConflicts != 1 {
		t.Fatalf("unexpected initial state: ticket=%s conflicts=%d", initial.Ticket.ID, initial.Work.OpenConflicts)
	}

	conflict := initial.Work.Conflicts[0]
	var resolved apiStateEnvelope
	status := callAPI(t, server.Client(), "POST",
		server.URL+"/api/tickets/T-2026-1842/conflicts/"+conflict.ID+"/resolve",
		ResolveConflictRequest{Actor: "chenxia", VersionID: conflict.Incoming.ID, MutationID: "api-resolve"}, &resolved)
	if status != 200 || resolved.State.Work.OpenConflicts != 0 {
		t.Fatalf("resolve status=%d conflicts=%d", status, resolved.State.Work.OpenConflicts)
	}

	var accepted apiStateEnvelope
	status = callAPI(t, server.Client(), "POST", server.URL+"/api/tickets/T-2026-1842/snapshots",
		AcceptSnapshotRequest{Actor: "chenxia", MutationID: "api-accept"}, &accepted)
	if status != 201 || accepted.Snapshot.ID == "" {
		t.Fatalf("accept status=%d snapshot=%q", status, accepted.Snapshot.ID)
	}
	snapshotID := accepted.Snapshot.ID

	var lost map[string]any
	status = callAPI(t, server.Client(), "POST",
		server.URL+"/api/tickets/T-2026-1842/snapshots/"+snapshotID+"/send?simulate=lost-response",
		SendSnapshotRequest{IdempotencyKey: snapshotID}, &lost)
	if status != http.StatusBadGateway {
		t.Fatalf("simulated loss status = %d, want 502", status)
	}

	var afterLoss StateResponse
	if status := callAPI(t, server.Client(), "GET", server.URL+"/api/state", nil, &afterLoss); status != 200 {
		t.Fatalf("state after loss status = %d", status)
	}
	if len(afterLoss.Ticket.Replies) != 1 || afterLoss.Snapshots[0].Status != "sent" {
		t.Fatalf("commit after simulated loss was not visible")
	}

	var retried apiStateEnvelope
	status = callAPI(t, server.Client(), "POST",
		server.URL+"/api/tickets/T-2026-1842/snapshots/"+snapshotID+"/send",
		SendSnapshotRequest{IdempotencyKey: snapshotID}, &retried)
	if status != 200 || !retried.Result.AlreadySent {
		t.Fatalf("retry status=%d alreadySent=%v", status, retried.Result.AlreadySent)
	}
	if len(retried.State.Ticket.Replies) != 1 {
		t.Fatalf("retry duplicated ticket writes: %d replies", len(retried.State.Ticket.Replies))
	}
	if retried.Result.TicketReplyID != afterLoss.Ticket.Replies[0].ID {
		t.Fatalf("retry returned a different ticket reply ID")
	}
}
