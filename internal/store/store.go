package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"inbox/internal/model"
)

// ErrNotFound is returned when a document or batch does not exist.
var ErrNotFound = errors.New("not found")

// Store persists the application state to a single JSON file. All mutations
// go through Mutate so writes are serialized and the on-disk file is
// replaced atomically (temp file + rename).
type Store struct {
	mu   sync.Mutex
	path string
	data *model.State
}

// Open loads the state file, creating it with an empty state if absent.
func Open(path string) (*Store, error) {
	data := model.NewState()
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(raw, data); err != nil {
			return nil, fmt.Errorf("parse state file %s: %w", path, err)
		}
		if data.Documents == nil {
			data.Documents = map[string]*model.Document{}
		}
		if data.Batches == nil {
			data.Batches = map[string]*model.Batch{}
		}
	case errors.Is(err, os.ErrNotExist):
		// keep the empty state, persist it below
	default:
		return nil, err
	}

	s := &Store{path: path, data: data}
	if err := s.persist(); err != nil {
		return nil, err
	}
	return s, nil
}

// Snapshot returns a deep copy of the current state so callers can read it
// without holding the lock.
func (s *Store) Snapshot() *model.State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return clone(s.data)
}

// Document returns a copy of one document.
func (s *Store) Document(id string) (*model.Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, ok := s.data.Documents[id]
	if !ok {
		return nil, ErrNotFound
	}
	return cloneDoc(doc), nil
}

// Batch returns a copy of one batch.
func (s *Store) Batch(id string) (*model.Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	batch, ok := s.data.Batches[id]
	if !ok {
		return nil, ErrNotFound
	}
	return cloneBatch(batch), nil
}

// Mutate runs fn under the write lock and atomically persists the resulting
// state when fn succeeds. An error from fn aborts the mutation without
// touching disk.
func (s *Store) Mutate(fn func(state *model.State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Work on a copy so a failed callback can never corrupt live state.
	working := clone(s.data)
	if err := fn(working); err != nil {
		return err
	}
	original := s.data
	s.data = working
	if err := s.persist(); err != nil {
		s.data = original // roll back the swap if the disk write failed
		return err
	}
	return nil
}

// persist writes state to a temp file and renames it over the real file.
// Callers must hold mu.
func (s *Store) persist() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".state-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, s.path)
}

func clone(in *model.State) *model.State {
	out := &model.State{
		NextDocSeq:   in.NextDocSeq,
		NextBatchSeq: in.NextBatchSeq,
		Documents:    make(map[string]*model.Document, len(in.Documents)),
		Batches:      make(map[string]*model.Batch, len(in.Batches)),
	}
	for id, doc := range in.Documents {
		out.Documents[id] = cloneDoc(doc)
	}
	for id, batch := range in.Batches {
		out.Batches[id] = cloneBatch(batch)
	}
	return out
}

func cloneDoc(in *model.Document) *model.Document {
	out := *in
	out.Reasons = append([]string(nil), in.Reasons...)
	out.Issues = append([]string(nil), in.Issues...)
	return &out
}

func cloneBatch(in *model.Batch) *model.Batch {
	out := *in
	out.ItemIDs = append([]string(nil), in.ItemIDs...)
	out.Results = append([]model.ItemResult(nil), in.Results...)
	return &out
}
