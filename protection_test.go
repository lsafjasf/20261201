package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestProtectionExtraction(t *testing.T) {
	text := "数据存储格式完全没有变化，迁移一般不超过10分钟。若灰度验证未通过，不会更新《升级说明》。"
	glossary := []string{"数据存储格式", "灰度验证", "升级说明"}
	report := inspectProtection(text, glossary)

	if report.Counts.Terms != 3 {
		t.Fatalf("terms = %d, want 3", report.Counts.Terms)
	}
	if report.Counts.Numbers != 1 {
		t.Fatalf("numbers = %d, want 1", report.Counts.Numbers)
	}
	if report.Counts.Quotes != 1 {
		t.Fatalf("quotes = %d, want 1", report.Counts.Quotes)
	}
	if report.Counts.Negations != 4 {
		t.Fatalf("negations = %d, want 4", report.Counts.Negations)
	}

	var scopes []string
	for _, item := range report.Items {
		if item.Kind == "negation" {
			scopes = append(scopes, item.Scope)
		}
	}
	joined := strings.Join(scopes, "|")
	for _, expected := range []string{"没有变化", "不超过10分钟", "未通过", "不会更新《升级说明》"} {
		if !strings.Contains(joined, expected) {
			t.Fatalf("missing negation scope %q in %q", expected, joined)
		}
	}
}

func TestEveryTonePreservesGuards(t *testing.T) {
	app := testApp(t)
	bootstrap := app.bootstrap()

	for _, tone := range toneCatalog {
		response, err := app.analyze(bootstrap.Document.ID, tone.ID)
		if err != nil {
			t.Fatalf("%s analyze: %v", tone.ID, err)
		}
		if len(response.Items) < len(bootstrap.Document.Versions[0].Sentences) {
			t.Fatalf("%s returned too few suggestions", tone.ID)
		}
		crossFound := false
		for _, item := range response.Items {
			if strings.TrimSpace(item.Reason) == "" {
				t.Fatalf("%s item %s has no reason", tone.ID, item.ID)
			}
			if item.Kind == "cross" {
				crossFound = true
				if len(item.OriginalSentences) != 2 || len(item.ProposedSentences) != 2 {
					t.Fatalf("%s cross item lost sentence references", tone.ID)
				}
			}
			if !item.Changed {
				continue
			}
			original := sentenceText(item.OriginalSentences)
			proposed := strings.Join(item.ProposedSentences, "")
			if missing := missingGuards(original, proposed, bootstrap.Document.Glossary); len(missing) > 0 {
				t.Fatalf("%s item %s lost guards: %#v", tone.ID, item.ID, missing)
			}
		}
		if !crossFound {
			t.Fatalf("%s did not produce a cross-sentence suggestion", tone.ID)
		}
	}
}

func testApp(t *testing.T) *App {
	t.Helper()
	app, err := newApp(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatalf("newApp: %v", err)
	}
	return app
}
