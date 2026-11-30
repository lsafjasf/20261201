package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestHTTPReviewFlow(t *testing.T) {
	service, _ := testService(t)
	web := fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<!doctype html><title>test</title>")},
	}
	server := httptest.NewServer(NewHandler(service, web))
	defer server.Close()

	bootstrap := getJSON[Bootstrap](t, server.URL+"/api/bootstrap")
	if len(bootstrap.Tables) != 1 || bootstrap.Stats.Pending != 2 {
		t.Fatalf("unexpected bootstrap: %#v", bootstrap)
	}

	lookup := getJSON[SourceLookup](
		t,
		server.URL+"/api/tables/tbl-batch-results/source?row=0&col=0",
	)
	if len(lookup.Locations) != 2 || lookup.Locations[1].Page != 2 {
		t.Fatalf("unexpected source lookup: %#v", lookup)
	}

	body := bytes.NewBufferString(`{"value":"99.8","note":"HTTP 回归测试"}`)
	request, err := http.NewRequest(
		http.MethodPut,
		server.URL+"/api/tables/tbl-batch-results/cells/3/3",
		body,
	)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(response.Body)
		t.Fatalf("update failed: %d %s", response.StatusCode, data)
	}
	var corrected CorrectionResult
	if err := json.NewDecoder(response.Body).Decode(&corrected); err != nil {
		t.Fatal(err)
	}
	if corrected.Cell.Value != "99.8" || corrected.Cell.Status != "confirmed" {
		t.Fatalf("unexpected corrected cell: %#v", corrected.Cell)
	}

	reparseRequest, err := http.NewRequest(
		http.MethodPost,
		server.URL+"/api/tables/tbl-batch-results/reparse",
		strings.NewReader("{}"),
	)
	if err != nil {
		t.Fatal(err)
	}
	reparseRequest.Header.Set("Content-Type", "application/json")
	reparseResponse, err := http.DefaultClient.Do(reparseRequest)
	if err != nil {
		t.Fatal(err)
	}
	defer reparseResponse.Body.Close()
	if reparseResponse.StatusCode != http.StatusOK {
		t.Fatalf("reparse failed: %d", reparseResponse.StatusCode)
	}
	var reparsed ReparseResult
	if err := json.NewDecoder(reparseResponse.Body).Decode(&reparsed); err != nil {
		t.Fatal(err)
	}
	if reparsed.PreservedFixes != 1 {
		t.Fatalf("expected one preserved fix, got %d", reparsed.PreservedFixes)
	}
	cell, ok := cellAt(&reparsed.Table, 3, 3)
	if !ok || cell.Value != "99.8" || cell.Status != "confirmed" {
		t.Fatalf("reparse overwrote correction: %#v", cell)
	}
}

func TestInvalidCoordinateReturnsBadRequest(t *testing.T) {
	service, _ := testService(t)
	web := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("ok")}}
	server := httptest.NewServer(NewHandler(service, web))
	defer server.Close()

	response, err := http.Get(server.URL + "/api/tables/tbl-batch-results/source?row=x&col=0")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", response.StatusCode)
	}
}

func getJSON[T any](t *testing.T, url string) T {
	t.Helper()
	response, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(response.Body)
		t.Fatalf("GET %s: %d %s", url, response.StatusCode, data)
	}
	var result T
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	return result
}
