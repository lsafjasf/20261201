package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"citationdesk/internal/domain"
	"citationdesk/internal/store"
	"citationdesk/internal/verify"
)

func testServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	dataPath := filepath.Join(t.TempDir(), "report.json")
	repository, err := store.Open(dataPath, "../../data/seed.json")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(New(repository, verify.NewEngine()))
	t.Cleanup(server.Close)
	return server, dataPath
}

func postJSON(t *testing.T, server *httptest.Server, path string, body any) commandResponse {
	t.Helper()
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.Post(server.URL+path, "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var result commandResponse
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, response = %+v", response.StatusCode, result)
	}
	return result
}

func claimByID(computed domain.Computed, id string) domain.ClaimResult {
	for _, claim := range computed.Claims {
		if claim.ID == id {
			return claim
		}
	}
	return domain.ClaimResult{}
}

func groupByID(computed domain.Computed, id string) domain.SourceGroup {
	for _, group := range computed.SourceGroups {
		if group.ID == id {
			return group
		}
	}
	return domain.SourceGroup{}
}

func TestRepairCitationRenumbersAndPersists(t *testing.T) {
	server, dataPath := testServer(t)
	result := postJSON(t, server, "/api/claims/claim-hydrogen/repair", map[string]string{
		"citation_id": "cit-hydrogen",
		"source_id":   "src-hydrogen-council",
		"quote":       "2025 年第三季度全球氢能项目投资环比增长 34%。",
	})
	hydrogen := claimByID(result.Workspace, "claim-hydrogen")
	if strings.Contains(hydrogen.RenderedText, "[?]") || !strings.Contains(hydrogen.RenderedText, "[10]") {
		t.Fatalf("repaired text was not renumbered: %q", hydrogen.RenderedText)
	}
	carbon := claimByID(result.Workspace, "claim-carbon-market")
	if carbon.Citations[0].Number != 11 {
		t.Fatalf("carbon citation number = %d, want 11", carbon.Citations[0].Number)
	}
	hydrogenGroup := groupByID(result.Workspace, hydrogen.Citations[0].GroupID)
	if hydrogenGroup.Number != 10 || hydrogenGroup.Uncited {
		t.Fatalf("hydrogen group not linked: %+v", hydrogenGroup)
	}

	reopened, err := store.Open(dataPath, "../../data/seed.json")
	if err != nil {
		t.Fatal(err)
	}
	persisted := verify.NewEngine().Compute(reopened.View())
	if claimByID(persisted, "claim-hydrogen").Citations[0].SourceID != "src-hydrogen-council" {
		t.Fatal("repair was not persisted to JSON")
	}
}

func TestDedupeRemovesRepeatedMarker(t *testing.T) {
	server, _ := testServer(t)
	result := postJSON(t, server, "/api/claims/claim-battery-price/dedupe", map[string]string{})
	claim := claimByID(result.Workspace, "claim-battery-price")
	if len(claim.Citations) != 1 || claim.DuplicateCount != 0 {
		t.Fatalf("duplicate citation still present: %+v", claim)
	}
	if strings.Contains(claim.Text, "cit-bat-archive") {
		t.Fatal("duplicate placeholder was not removed from article text")
	}
	if result.Workspace.Stats.DuplicateCitations != 0 {
		t.Fatalf("duplicate stat = %d, want 0", result.Workspace.Stats.DuplicateCitations)
	}
}

func TestSyncVersionAndManualReview(t *testing.T) {
	server, _ := testServer(t)
	synced := postJSON(t, server, "/api/claims/claim-carbon-market/citations/cit-carbon-wb/sync", map[string]string{})
	carbon := claimByID(synced.Workspace, "claim-carbon-market")
	if carbon.Citations[0].SourceUpdated || carbon.Citations[0].Status != "verified" {
		t.Fatalf("version was not synchronized: %+v", carbon.Citations[0])
	}

	manual := postJSON(t, server, "/api/manual/manual-provincial-note", map[string]any{
		"note":     "已向来源方补齐访谈纪要链接。",
		"resolved": true,
	})
	entry := manual.Workspace.ManualEntries[0]
	if !entry.Resolved || entry.Note == "" {
		t.Fatalf("manual entry not updated: %+v", entry)
	}
	if !strings.Contains(entry.Raw, "[12]") {
		t.Fatal("original unparsed text was not preserved")
	}
	if manual.Workspace.Stats.UnresolvedManual != 0 {
		t.Fatalf("unresolved manual = %d, want 0", manual.Workspace.Stats.UnresolvedManual)
	}
}
