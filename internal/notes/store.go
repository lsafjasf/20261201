// Package notes persists review notes in a single JSON file.
package notes

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Note is a saved review annotation linked to a diff row.
type Note struct {
	ID        string    `json:"id"`
	SessionID string    `json:"sessionId"`
	RowID     int       `json:"rowId"`
	Type      string    `json:"type"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	OldName   string    `json:"oldName"`
	NewName   string    `json:"newName"`
	CreatedAt time.Time `json:"createdAt"`
}

// Store is a mutex-protected JSON file repository.
type Store struct {
	mu   sync.Mutex
	path string
}

// NewStore creates the data directory and loads (or initializes) the JSON file.
func NewStore(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	path := filepath.Join(dataDir, "notes.json")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := os.WriteFile(path, []byte("[]\n"), 0o644); err != nil {
			return nil, fmt.Errorf("initialize notes file: %w", err)
		}
	} else if err != nil {
		return nil, fmt.Errorf("stat notes file: %w", err)
	}
	store := &Store{path: path}
	if _, err := store.readLocked(); err != nil {
		return nil, fmt.Errorf("load notes file: %w", err)
	}
	return store, nil
}

// List returns every note, optionally filtered by session id.
func (s *Store) List(sessionID string) ([]Note, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	all, err := s.readLocked()
	if err != nil {
		return nil, err
	}
	if sessionID == "" {
		return all, nil
	}
	filtered := make([]Note, 0, len(all))
	for _, note := range all {
		if note.SessionID == sessionID {
			filtered = append(filtered, note)
		}
	}
	return filtered, nil
}

// Add appends a note and returns the persisted copy.
func (s *Store) Add(note Note) (Note, error) {
	if strings.TrimSpace(note.Content) == "" {
		return Note{}, fmt.Errorf("note content must not be empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	all, err := s.readLocked()
	if err != nil {
		return Note{}, err
	}
	if note.ID == "" {
		note.ID = fmt.Sprintf("note-%d-%03d", time.Now().UnixNano(), len(all))
	}
	note.CreatedAt = time.Now().UTC()
	all = append(all, note)
	if err := s.writeLocked(all); err != nil {
		return Note{}, err
	}
	return note, nil
}

// Delete removes a note by id and reports whether it existed.
func (s *Store) Delete(id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	all, err := s.readLocked()
	if err != nil {
		return false, err
	}
	next := make([]Note, 0, len(all))
	found := false
	for _, note := range all {
		if note.ID == id {
			found = true
			continue
		}
		next = append(next, note)
	}
	if !found {
		return false, nil
	}
	if err := s.writeLocked(next); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) readLocked() ([]Note, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return nil, err
	}
	var notes []Note
	if len(data) == 0 {
		return []Note{}, nil
	}
	if err := json.Unmarshal(data, &notes); err != nil {
		return nil, err
	}
	return notes, nil
}

func (s *Store) writeLocked(notes []Note) error {
	data, err := json.MarshalIndent(notes, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
