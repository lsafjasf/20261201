package archive

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestStoreSameNameSuffixAndRestore(t *testing.T) {
	root := t.TempDir()
	fs := NewFS(root)

	if err := fs.WriteInbox("DOC-000001", "report.txt", "first"); err != nil {
		t.Fatal(err)
	}
	if err := fs.WriteInbox("DOC-000002", "report.txt", "second"); err != nil {
		t.Fatal(err)
	}

	first, err := fs.Store("DOC-000001", "report.txt", "finance")
	if err != nil {
		t.Fatal(err)
	}
	second, err := fs.Store("DOC-000002", "report.txt", "finance")
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatalf("same-name files must get distinct stored names: %q", first)
	}
	if _, err := os.Stat(filepath.Join(root, "archive", "finance", second)); err != nil {
		t.Fatalf("suffixed archive file missing: %v", err)
	}

	if err := fs.Restore("DOC-000001", "report.txt", "finance", first); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(fs.InboxPath("DOC-000001", "report.txt")); err != nil {
		t.Fatalf("inbox file not restored: %v", err)
	}
	// Idempotent: restoring again without the archive file must not error.
	if err := fs.Restore("DOC-000001", "report.txt", "finance", first); err != nil {
		t.Fatalf("second restore should be a no-op: %v", err)
	}
}

func TestStoreInjectedFailure(t *testing.T) {
	root := t.TempDir()
	fs := NewFS(root)
	if err := fs.WriteInbox("DOC-000003", "ops__fail__.csv", "data"); err != nil {
		t.Fatal(err)
	}
	_, err := fs.Store("DOC-000003", "ops__fail__.csv", "engineering")
	if !errors.Is(err, ErrInjected) {
		t.Fatalf("want ErrInjected, got %v", err)
	}
	if _, err := os.Stat(fs.InboxPath("DOC-000003", "ops__fail__.csv")); err != nil {
		t.Fatalf("failed store must leave the inbox payload in place: %v", err)
	}
}

func TestSanitizePathTraversal(t *testing.T) {
	if got := sanitizePathSegment("../../etc"); got == ".." || got == "" {
		t.Fatalf("unsafe segment not sanitized: %q", got)
	}
}
