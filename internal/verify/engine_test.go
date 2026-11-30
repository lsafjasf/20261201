package verify

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"citationdesk/internal/domain"
)

func loadSeed(t *testing.T) domain.Workspace {
	t.Helper()
	data, err := os.ReadFile("../../data/seed.json")
	if err != nil {
		t.Fatal(err)
	}
	var workspace domain.Workspace
	if err := json.Unmarshal(data, &workspace); err != nil {
		t.Fatal(err)
	}
	return workspace
}

func TestComputeClassifiesEvidence(t *testing.T) {
	computed := NewEngine().Compute(loadSeed(t))
	if computed.Stats.Claims != 8 {
		t.Fatalf("claims = %d, want 8", computed.Stats.Claims)
	}
	if computed.Stats.Corroborated != 2 {
		t.Fatalf("corroborated = %d, want 2", computed.Stats.Corroborated)
	}
	if computed.Stats.Conflicts != 1 {
		t.Fatalf("conflicts = %d, want 1", computed.Stats.Conflicts)
	}
	if computed.Stats.InvalidCitations != 1 || computed.Stats.StaleSources != 1 || computed.Stats.DuplicateCitations != 1 {
		t.Fatalf("unexpected review stats: %+v", computed.Stats)
	}
	if computed.Stats.UnresolvedManual != 1 {
		t.Fatalf("unresolved manual = %d, want 1", computed.Stats.UnresolvedManual)
	}

	claims := make(map[string]domain.ClaimResult)
	for _, claim := range computed.Claims {
		claims[claim.ID] = claim
		if claim.RenderedText == "" {
			t.Fatalf("claim %s has empty rendered text", claim.ID)
		}
	}
	if claims["claim-ev"].Verdict != "corroborated" {
		t.Fatalf("EV verdict = %s", claims["claim-ev"].Verdict)
	}
	if claims["claim-offshore-wind"].Verdict != "conflict" {
		t.Fatalf("wind verdict = %s", claims["claim-offshore-wind"].Verdict)
	}
	if !strings.Contains(claims["claim-offshore-wind"].Citations[0].Evidence, "6.9") {
		t.Fatalf("wind evidence not aligned to new capacity: %s", claims["claim-offshore-wind"].Citations[0].Evidence)
	}
	if !strings.Contains(claims["claim-hydrogen"].RenderedText, "[?]") {
		t.Fatalf("invalid citation marker not preserved: %s", claims["claim-hydrogen"].RenderedText)
	}
	if claims["claim-carbon-market"].Verdict != "single_source" {
		t.Fatalf("carbon market verdict = %s", claims["claim-carbon-market"].Verdict)
	}
}

func TestComputeMergesDuplicateSourcesAndNumbers(t *testing.T) {
	computed := NewEngine().Compute(loadSeed(t))
	seenNumbers := make(map[int]string)
	duplicateGroups := 0
	for _, group := range computed.SourceGroups {
		if group.DuplicateCount > 0 {
			duplicateGroups++
		}
		if group.Number == 0 {
			continue
		}
		if previous, exists := seenNumbers[group.Number]; exists {
			t.Fatalf("number %d used by both %s and %s", group.Number, previous, group.ID)
		}
		seenNumbers[group.Number] = group.ID
	}
	if duplicateGroups != 1 {
		t.Fatalf("duplicate groups = %d, want 1", duplicateGroups)
	}
	if len(seenNumbers) != 10 {
		t.Fatalf("numbered groups = %d, want 10", len(seenNumbers))
	}
}
