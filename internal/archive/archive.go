// Package archive moves document payloads between an inbox directory and a
// directory-based archive. It is a small, testable filesystem abstraction so
// the batch service can inject deterministic failures without real I/O bugs.
package archive

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// FailMarker in a document name makes Store fail deterministically. It lets the
// UI and tests demonstrate partial batch failures and the retry flow.
const FailMarker = "__fail__"

// ErrInjected is returned when a name contains FailMarker.
var ErrInjected = errors.New("injected archive failure")

var unsafeChars = regexp.MustCompile(`[^A-Za-z0-9._\-\p{Han}]+`)

// FS manages payload files on disk.
type FS struct {
	inboxDir   string
	archiveDir string
}

// NewFS prepares (but does not create) an FS rooted at dataDir.
func NewFS(dataDir string) *FS {
	return &FS{
		inboxDir:   filepath.Join(dataDir, "inbox"),
		archiveDir: filepath.Join(dataDir, "archive"),
	}
}

// InboxPath is the payload location for an inbox document.
func (f *FS) InboxPath(documentID, name string) string {
	return filepath.Join(f.inboxDir, documentID+"__"+sanitize(name))
}

// WriteInbox creates a payload file in the inbox.
func (f *FS) WriteInbox(documentID, name, body string) error {
	if err := os.MkdirAll(f.inboxDir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(f.InboxPath(documentID, name), []byte(body), 0o644)
}

// Store moves an inbox payload into archiveDir/targetDir, resolving same-name
// collisions by appending -1, -2, ... before the extension. It returns the
// final stored file name (relative to the target directory).
func (f *FS) Store(documentID, name, targetDir string) (string, error) {
	if strings.Contains(name, FailMarker) {
		return "", fmt.Errorf("%w: %s", ErrInjected, name)
	}
	source := f.InboxPath(documentID, name)
	dir := filepath.Join(f.archiveDir, sanitizePathSegment(targetDir))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}

	final := uniqueName(dir, sanitize(name))
	if err := os.Rename(source, filepath.Join(dir, final)); err != nil {
		return "", err
	}
	return final, nil
}

// Restore moves an archived payload back into the inbox. A missing archive
// file is treated as already restored so rollback stays idempotent.
func (f *FS) Restore(documentID, originalName, targetDir, storedName string) error {
	source := filepath.Join(f.archiveDir, sanitizePathSegment(targetDir), storedName)
	err := os.Rename(source, f.InboxPath(documentID, originalName))
	switch {
	case err == nil:
		return nil
	case errors.Is(err, os.ErrNotExist):
		return nil
	default:
		return err
	}
}

// uniqueName appends a numeric suffix while a file name exists in dir.
func uniqueName(dir, name string) string {
	candidate := name
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 1; ; i++ {
		if _, err := os.Stat(filepath.Join(dir, candidate)); errors.Is(err, os.ErrNotExist) {
			return candidate
		}
		candidate = fmt.Sprintf("%s-%d%s", base, i, ext)
	}
}

// sanitize replaces characters that are unsafe inside a single file name.
func sanitize(name string) string {
	name = filepath.Base(filepath.Clean("/" + name))
	name = unsafeChars.ReplaceAllString(name, "_")
	name = strings.Trim(name, "._")
	if name == "" {
		return "untitled"
	}
	return name
}

// sanitizePathSegment protects directory names used under the archive root.
func sanitizePathSegment(segment string) string {
	segment = filepath.Base(filepath.Clean("/" + segment))
	segment = unsafeChars.ReplaceAllString(segment, "_")
	if segment == "" || segment == "." || segment == string(filepath.Separator) {
		return "general"
	}
	return segment
}
