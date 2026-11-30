// Package store persists the clustering state as JSON files with atomic
// replacement, versioned history snapshots and rollback support.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"faqcluster/internal/model"
)

const (
	stateFile   = "state.json"
	historyFile = "history.json"
	historyDir  = "history"
	maxHistory  = 50
)

// ErrVersionNotFound is returned when rolling back to an unknown version.
var ErrVersionNotFound = errors.New("history version not found")

// Store guards the state with a mutex; all mutations go through Mutate.
type Store struct {
	mu      sync.Mutex
	dir     string
	state   *model.State
	history []model.HistoryEntry
}

// Open loads existing state from dir, or initializes a fresh one.
func Open(dir string) (*Store, error) {
	s := &Store{dir: dir}
	if err := os.MkdirAll(filepath.Join(dir, historyDir), 0o755); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, stateFile))
	switch {
	case errors.Is(err, os.ErrNotExist):
		s.state = model.NewState()
	case err != nil:
		return nil, fmt.Errorf("read state: %w", err)
	default:
		var st model.State
		if err := json.Unmarshal(data, &st); err != nil {
			return nil, fmt.Errorf("corrupt state file %s: %w", stateFile, err)
		}
		s.state = &st
	}
	if data, err := os.ReadFile(filepath.Join(dir, historyFile)); err == nil {
		_ = json.Unmarshal(data, &s.history)
	}
	return s, nil
}

// View returns a deep copy of the current state, safe to read without locks.
func (s *Store) View() *model.State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return deepCopy(s.state)
}

// History returns the recorded mutation log, newest last.
func (s *Store) History() []model.HistoryEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]model.HistoryEntry, len(s.history))
	copy(out, s.history)
	return out
}

func deepCopy(st *model.State) *model.State {
	data, _ := json.Marshal(st)
	var cp model.State
	_ = json.Unmarshal(data, &cp)
	return &cp
}

// Mutate applies fn to a working copy of the state. If fn returns an error,
// nothing is persisted and the on-disk state is untouched. On success the new
// state is committed atomically and a history snapshot is recorded.
func (s *Store) Mutate(action, detail string, fn func(*model.State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	work := deepCopy(s.state)
	if err := fn(work); err != nil {
		return err
	}
	if err := validate(work); err != nil {
		return fmt.Errorf("invalid resulting state: %w", err)
	}
	work.Version = s.state.Version + 1
	work.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if err := s.commitLocked(work, action, detail); err != nil {
		return err
	}
	return nil
}

// commitLocked persists work as the new current state plus a snapshot.
func (s *Store) commitLocked(work *model.State, action, detail string) error {
	snap := filepath.Join(s.dir, historyDir, fmt.Sprintf("v%d.json", work.Version))
	data, err := json.MarshalIndent(work, "", "  ")
	if err != nil {
		return err
	}
	if err := atomicWrite(snap, data); err != nil {
		return fmt.Errorf("write snapshot: %w", err)
	}
	if err := atomicWrite(filepath.Join(s.dir, stateFile), data); err != nil {
		return fmt.Errorf("write state: %w", err)
	}
	s.state = work
	s.history = append(s.history, model.HistoryEntry{
		Version: work.Version,
		At:      work.UpdatedAt,
		Action:  action,
		Detail:  detail,
	})
	s.pruneLocked()
	return atomicWriteJSON(filepath.Join(s.dir, historyFile), s.history)
}
