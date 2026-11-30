package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

type Store struct {
	mu   sync.RWMutex
	path string
	data *Data
}

func NewStore(path string) (*Store, error) {
	store := &Store{path: path}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		data := seedData()
		store.data = data
		if err := store.persist(data); err != nil {
			return nil, fmt.Errorf("seed store: %w", err)
		}
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read store: %w", err)
	}

	var data Data
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("decode store: %w", err)
	}
	normalizeData(&data)
	store.data = &data
	return store, nil
}

func normalizeData(data *Data) {
	if data.Drafts == nil {
		data.Drafts = map[string]*Draft{}
	}
	if data.Snapshots == nil {
		data.Snapshots = map[string][]*Snapshot{}
	}
	if data.Mutations == nil {
		data.Mutations = map[string]MutationRecord{}
	}
}

func (s *Store) Read() *Data {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data
}

func (s *Store) Update(fn func(*Data) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	next, err := cloneData(s.data)
	if err != nil {
		return fmt.Errorf("clone store: %w", err)
	}
	if err := fn(next); err != nil {
		return err
	}
	if err := s.persist(next); err != nil {
		return err
	}
	s.data = next
	return nil
}

func cloneData(data *Data) (*Data, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	var cloned Data
	if err := json.Unmarshal(raw, &cloned); err != nil {
		return nil, err
	}
	normalizeData(&cloned)
	return &cloned, nil
}

func (s *Store) persist(data *Data) error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".store-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary store: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	encoder := json.NewEncoder(tmp)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(data); err != nil {
		tmp.Close()
		return fmt.Errorf("encode store: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync store: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close store: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("replace store: %w", err)
	}
	if dirHandle, err := os.Open(dir); err == nil {
		_ = dirHandle.Sync()
		_ = dirHandle.Close()
	}
	return nil
}
