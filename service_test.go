package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplySubsetAndBranchFromCheckout(t *testing.T) {
	app := testApp(t)
	docID := app.bootstrap().Document.ID

	first, err := app.analyze(docID, "professional")
	if err != nil {
		t.Fatal(err)
	}
	s1 := findSuggestion(t, first.Items, "s-S1")
	doc, err := app.apply(docID, ApplyRequest{
		BaseVersionID: first.BaseVersionID,
		Tone:          "professional",
		SuggestionIDs: []string{s1.ID},
	})
	if err != nil {
		t.Fatalf("apply subset: %v", err)
	}
	if doc.CurrentVersionID != "v2" {
		t.Fatalf("current = %s, want v2", doc.CurrentVersionID)
	}
	v2, _ := documentVersion(doc, "v2")
	if v2.ParentID != "v1" {
		t.Fatalf("v2 parent = %s, want v1", v2.ParentID)
	}
	if v2.Sentences[0].Text != s1.ProposedSentences[0] {
		t.Fatalf("selected sentence was not updated")
	}
	if v2.Sentences[1].Text != "数据存储格式完全没有变化，旧数据升级后可以直接用，迁移一般不超过10分钟。" {
		t.Fatalf("unselected sentence changed: %s", v2.Sentences[1].Text)
	}

	if _, err := app.checkout(docID, CheckoutRequest{VersionID: "v1"}); err != nil {
		t.Fatalf("checkout v1: %v", err)
	}
	second, err := app.analyze(docID, "professional")
	if err != nil {
		t.Fatal(err)
	}
	s4 := findSuggestion(t, second.Items, "s-S4")
	doc, err = app.apply(docID, ApplyRequest{
		BaseVersionID: second.BaseVersionID,
		Tone:          "professional",
		SuggestionIDs: []string{s4.ID},
	})
	if err != nil {
		t.Fatalf("apply from check out: %v", err)
	}
	if doc.CurrentVersionID != "v3" {
		t.Fatalf("current = %s, want v3", doc.CurrentVersionID)
	}
	v3, _ := documentVersion(doc, "v3")
	if v3.ParentID != "v1" {
		t.Fatalf("v3 parent = %s, want v1", v3.ParentID)
	}
	children := 0
	for _, version := range doc.Versions {
		if version.ParentID == "v1" {
			children++
		}
	}
	if children != 2 {
		t.Fatalf("v1 has %d children, want 2 branches", children)
	}
}

func TestApplyCrossSuggestionKeepsSourceRefs(t *testing.T) {
	app := testApp(t)
	docID := app.bootstrap().Document.ID
	analysis, err := app.analyze(docID, "concise")
	if err != nil {
		t.Fatal(err)
	}
	cross := findSuggestion(t, analysis.Items, "x-S1-S2")
	doc, err := app.apply(docID, ApplyRequest{
		BaseVersionID: analysis.BaseVersionID,
		Tone:          "concise",
		SuggestionIDs: []string{cross.ID},
	})
	if err != nil {
		t.Fatalf("apply cross: %v", err)
	}
	current, _ := documentVersion(doc, doc.CurrentVersionID)
	if current.Sentences[0].SourceRefs[0] != "原句 01" || current.Sentences[1].SourceRefs[0] != "原句 02" {
		t.Fatalf("source refs were not preserved: %#v", current.Sentences[:2])
	}
	if !strings.HasPrefix(current.Sentences[1].Text, "同时，") {
		t.Fatalf("cross connector missing: %s", current.Sentences[1].Text)
	}
}

func TestOverlappingSuggestionsAreRejected(t *testing.T) {
	app := testApp(t)
	docID := app.bootstrap().Document.ID
	analysis, err := app.analyze(docID, "professional")
	if err != nil {
		t.Fatal(err)
	}
	_, err = app.apply(docID, ApplyRequest{
		BaseVersionID: analysis.BaseVersionID,
		Tone:          "professional",
		SuggestionIDs: []string{"s-S1", "x-S1-S2"},
	})
	var typed *appError
	if !errors.As(err, &typed) || typed.Status != 400 {
		t.Fatalf("overlap error = %v, want 400", err)
	}
}

func TestStaleBaseIsRejected(t *testing.T) {
	app := testApp(t)
	docID := app.bootstrap().Document.ID
	_, err := app.apply(docID, ApplyRequest{
		BaseVersionID: "missing",
		Tone:          "professional",
		SuggestionIDs: []string{"s-S1"},
	})
	var typed *appError
	if !errors.As(err, &typed) || typed.Status != 409 {
		t.Fatalf("stale base error = %v, want 409", err)
	}
}

func TestStoreReloadsPersistedVersions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.json")
	app, err := newApp(path)
	if err != nil {
		t.Fatal(err)
	}
	docID := app.bootstrap().Document.ID
	analysis, err := app.analyze(docID, "professional")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.apply(docID, ApplyRequest{
		BaseVersionID: analysis.BaseVersionID,
		Tone:          "professional",
		SuggestionIDs: []string{"s-S1"},
	}); err != nil {
		t.Fatal(err)
	}

	reloaded, err := newApp(path)
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	document := reloaded.bootstrap().Document
	if document.CurrentVersionID != "v2" || len(document.Versions) != 2 {
		t.Fatalf("persisted document = current %s / %d versions", document.CurrentVersionID, len(document.Versions))
	}
}

func findSuggestion(t *testing.T, items []Suggestion, id string) Suggestion {
	t.Helper()
	for _, item := range items {
		if item.ID == id {
			return item
		}
	}
	t.Fatalf("suggestion %s not found", id)
	return Suggestion{}
}
