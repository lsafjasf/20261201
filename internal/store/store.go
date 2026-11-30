package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"learningpath/internal/domain"
)

var ErrNotFound = errors.New("not found")

// Store persists the whole DB in one JSON file and serializes access.
type Store struct {
	mu   sync.RWMutex
	path string
	db   *domain.DB
}

func Open(path string) (*Store, error) {
	s := &Store{path: path, db: domain.NewDB()}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s, s.persist()
		}
		return nil, err
	}
	if err := json.Unmarshal(data, s.db); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if s.db.Materials == nil {
		s.db = domain.NewDB()
	}
	return s, nil
}

// Read runs fn under a read lock.
func (s *Store) Read(fn func(db *domain.DB)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.db)
}

// Update runs fn under a write lock and persists afterwards.
func (s *Store) Update(fn func(db *domain.DB) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(s.db); err != nil {
		return err
	}
	return s.persist()
}

func (s *Store) persist() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.db, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
