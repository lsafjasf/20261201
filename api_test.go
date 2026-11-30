package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newTestServer(t *testing.T) (*httptest.Server, *Store) {
	t.Helper()
	store, _ := newTestStore(t)
	server := httptest.NewServer(newAPIHandler(store, http.NotFoundHandler()))
	t.Cleanup(server.Close)
	return server, store
}

func TestAPIMatchAdoptAndCandidateFlow(t *testing.T) {
	server, _ := newTestServer(t)
	client := server.Client()

	matchResponse := postJSON(t, client, server.URL+"/api/match", map[string]string{
		"message": "课程没有开课，7 天无理由退款还算数吗？",
	})
	if matchResponse.StatusCode != http.StatusOK {
		t.Fatalf("match status: %d", matchResponse.StatusCode)
	}
	var match MatchResult
	decodeResponse(t, matchResponse, &match)
	if match.ConflictCount != 1 {
		t.Fatalf("expected one conflict from API, got %d", match.ConflictCount)
	}

	adoptResponse := postJSON(t, client, server.URL+"/api/adoptions", map[string]string{
		"knowledge_id":     "kn-rf-window-v31",
		"customer_message": "客户确认未开课",
		"adopted_by":       "陈然",
	})
	if adoptResponse.StatusCode != http.StatusCreated {
		t.Fatalf("adopt status: %d", adoptResponse.StatusCode)
	}
	var adoption Adoption
	decodeResponse(t, adoptResponse, &adoption)
	if adoption.Reference != "KB-REF-2024-031" || adoption.PolicyVersion != "v3.1" {
		t.Fatalf("adoption lost version reference: %+v", adoption)
	}

	invalidCandidate := postJSON(t, client, server.URL+"/api/candidates", map[string]string{
		"question_id": "q-refund-window",
		"content":     "这是一条足够长的候选应答，但没有指定版本。",
	})
	if invalidCandidate.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing conflict version, got %d", invalidCandidate.StatusCode)
	}

	candidateResponse := postJSON(t, client, server.URL+"/api/candidates", map[string]string{
		"question_id":  "q-refund-window",
		"knowledge_id": "kn-rf-window-v40",
		"content":      "候选应答明确引用 v4.0，并说明审核与到账时间。",
		"note":         "API 测试",
		"submitted_by": "陈然",
	})
	if candidateResponse.StatusCode != http.StatusCreated {
		t.Fatalf("candidate status: %d", candidateResponse.StatusCode)
	}
	var candidate Candidate
	decodeResponse(t, candidateResponse, &candidate)
	if candidate.PolicyVersion != "v4.0" || candidate.SubmittedAt.IsZero() {
		t.Fatalf("candidate missing version or timestamp: %+v", candidate)
	}

	bootstrapResponse, err := client.Get(server.URL + "/api/bootstrap")
	if err != nil {
		t.Fatalf("bootstrap request: %v", err)
	}
	defer bootstrapResponse.Body.Close()
	if bootstrapResponse.StatusCode != http.StatusOK {
		t.Fatalf("bootstrap status: %d", bootstrapResponse.StatusCode)
	}
	var bootstrap Bootstrap
	decodeResponse(t, bootstrapResponse, &bootstrap)
	if bootstrap.Stats.Conflicts != 1 || bootstrap.Stats.NeedsReview < 2 {
		t.Fatalf("unexpected bootstrap stats: %+v", bootstrap.Stats)
	}
}

func TestAPIEarlierVersionOrEmptyInputIsRejected(t *testing.T) {
	server, _ := newTestServer(t)
	response := postJSON(t, server.Client(), server.URL+"/api/match", map[string]string{"message": "  "})
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty message, got %d", response.StatusCode)
	}
	response = postJSON(t, server.Client(), server.URL+"/api/adoptions", map[string]string{"knowledge_id": "missing"})
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing knowledge, got %d", response.StatusCode)
	}
}

func postJSON(t *testing.T, client *http.Client, url string, value any) *http.Response {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	response, err := client.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	return response
}

func decodeResponse(t *testing.T, response *http.Response, target any) {
	t.Helper()
	defer response.Body.Close()
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		t.Fatalf("decode response: %v", err)
	}
}
