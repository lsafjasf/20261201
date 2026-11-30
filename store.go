package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// Store persists events to a single JSON file. All access goes
// through the mutex so the HTTP handlers stay race-free.
type Store struct {
	mu     sync.Mutex
	path   string
	events []Event
	nextID int
}

type storeFile struct {
	Events []Event `json:"events"`
	NextID int     `json:"nextId"`
}

func openStore(path string) (*Store, error) {
	s := &Store{path: path, events: []Event{}, nextID: 1}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var f storeFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	if f.Events != nil {
		s.events = f.Events
	}
	if f.NextID > 0 {
		s.nextID = f.NextID
	}
	return s, nil
}

// saveLocked writes the whole store atomically (tmp file + rename).
// Caller must hold s.mu.
func (s *Store) saveLocked() error {
	f := storeFile{Events: s.events, NextID: s.nextID}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// reset clears all events (used by the demo reseed endpoint).
func (s *Store) reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = []Event{}
	s.nextID = 1
	return s.saveLocked()
}
