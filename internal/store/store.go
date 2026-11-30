package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

var ErrNotFound = errors.New("record not found")

// Store owns the JSON state files inside Dir.
type Store struct {
	Dir string

	mu sync.RWMutex
}

func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	return &Store{Dir: dir}, nil
}

func (s *Store) path(name string) string { return filepath.Join(s.Dir, name) }

// Load decodes name into out. Missing files leave out untouched.
func (s *Store) Load(name string, out any) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	data, err := os.ReadFile(s.path(name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, out)
}

// Save atomically replaces name using a temp file + rename.
func (s *Store) Save(name string, in any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeLocked(name, in)
}

func (s *Store) writeLocked(name string, in any) error {
	data, err := json.MarshalIndent(in, "", "  ")
	if err != nil {
		return err
	}
	final := s.path(name)
	tmp := final + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, final); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// Config helpers -----------------------------------------------------------

func (s *Store) LoadConfig() (ConfigDoc, error) {
	var cfg ConfigDoc
	err := s.Load("config.json", &cfg)
	return cfg, err
}

func (s *Store) SaveConfig(cfg ConfigDoc) error {
	return s.Save("config.json", cfg)
}

// Index helpers ------------------------------------------------------------

func (s *Store) LoadIndex() (IndexDoc, error) {
	var idx IndexDoc
	err := s.Load("index.json", &idx)
	return idx, err
}

func (s *Store) SaveIndex(idx IndexDoc) error {
	return s.Save("index.json", idx)
}

// Saved-search helpers -----------------------------------------------------

func (s *Store) LoadSaved() (SavedDoc, error) {
	var doc SavedDoc
	if err := s.Load("searches.json", &doc); err != nil {
		return doc, err
	}
	if doc.Next == 0 {
		doc.Next = 1
	}
	return doc, nil
}

func (s *Store) AddSaved(item SavedSearch) (SavedSearch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var doc SavedDoc
	if err := s.loadLocked("searches.json", &doc); err != nil {
		return SavedSearch{}, err
	}
	if doc.Next == 0 {
		doc.Next = 1
	}
	item.ID = doc.Next
	doc.Next++
	doc.Items = append(doc.Items, item)
	if err := s.writeLocked("searches.json", doc); err != nil {
		return SavedSearch{}, err
	}
	return item, nil
}

func (s *Store) DeleteSaved(id int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var doc SavedDoc
	if err := s.loadLocked("searches.json", &doc); err != nil {
		return err
	}
	kept := doc.Items[:0]
	found := false
	for _, it := range doc.Items {
		if it.ID == id {
			found = true
			continue
		}
		kept = append(kept, it)
	}
	if !found {
		return fmt.Errorf("%w: saved search #%d", ErrNotFound, id)
	}
	doc.Items = kept
	return s.writeLocked("searches.json", doc)
}

func (s *Store) loadLocked(name string, out any) error {
	data, err := os.ReadFile(s.path(name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, out)
}
