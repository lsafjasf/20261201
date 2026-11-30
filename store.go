package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Store persists all application state as JSON files on disk.
type Store struct {
	root string
	mu   sync.Mutex
}

func NewStore(root string) *Store {
	return &Store{root: root}
}

var ErrNotFound = errors.New("not found")

func (s *Store) path(kind, id string) string {
	return filepath.Join(s.root, kind, id+".json")
}

func (s *Store) save(kind, id string, v any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path(kind, id) + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path(kind, id))
}

func (s *Store) load(kind, id string, v any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.path(kind, id))
	if errors.Is(err, os.ErrNotExist) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// list returns every JSON document of a kind, newest first by ID.
func (s *Store) list(kind string, decode func(id string, raw []byte) (any, error)) ([]any, error) {
	s.mu.Lock()
	entries, err := os.ReadDir(filepath.Join(s.root, kind))
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".json" {
			names = append(names, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	var out []any
	for _, name := range names {
		id := name[:len(name)-len(".json")]
		s.mu.Lock()
		raw, err := os.ReadFile(s.path(kind, id))
		s.mu.Unlock()
		if err != nil {
			continue
		}
		v, err := decode(id, raw)
		if err != nil {
			continue
		}
		out = append(out, v)
	}
	return out, nil
}

func newID(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}
