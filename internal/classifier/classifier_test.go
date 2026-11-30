package classifier

import (
	"testing"

	"inbox/internal/model"
)

func TestClassifyDirectoryAndPriority(t *testing.T) {
	got := Classify("invoice-q4.pdf", "payment receipt for billing, urgent deadline")
	if got.Dir != "finance" {
		t.Fatalf("Dir = %q, want finance", got.Dir)
	}
	if got.Priority != model.PriorityHigh {
		t.Fatalf("Priority = %q, want high (urgent keyword)", got.Priority)
	}
	if len(got.Reasons) == 0 {
		t.Fatal("expected at least one classification reason")
	}
	if got.Conflict {
		t.Fatal("did not expect a conflict for matching name and body")
	}
}

func TestClassifyDefaultDirectory(t *testing.T) {
	got := Classify("notes.txt", "just some generic thoughts")
	if got.Dir != defaultDir {
		t.Fatalf("Dir = %q, want %s", got.Dir, defaultDir)
	}
	if got.Priority != model.PriorityNormal {
		t.Fatalf("Priority = %q, want normal", got.Priority)
	}
}

func TestClassifyConflict(t *testing.T) {
	// File name points to finance while the body points to legal with
	// comparable confidence so the conflict rule fires.
	got := Classify("invoice-dispute.pdf", "contract terms under review")
	if !got.Conflict {
		t.Fatalf("expected conflict, got %+v", got)
	}
	if got.NameDir == got.BodyDir {
		t.Fatalf("name and body dirs should differ: %q vs %q", got.NameDir, got.BodyDir)
	}
}

func TestClassifyChineseKeywords(t *testing.T) {
	got := Classify("合同续签.doc", "法务协议与合规要求")
	if got.Dir != "legal" {
		t.Fatalf("Dir = %q, want legal", got.Dir)
	}
}
