package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

type Store struct {
	mu    sync.Mutex
	path  string
	state State
}

func OpenStore(path string) (*Store, error) {
	s := &Store{path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.state = seedState()
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &s.state); err != nil {
		return nil, err
	}
	if s.state.Briefs == nil {
		s.state.Briefs = map[string]Brief{}
	}
	return s, nil
}

// saveLocked writes state atomically; caller must hold s.mu.
func (s *Store) saveLocked() error {
	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Clean(s.path))
}

func (s *Store) Snapshot() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

func (s *Store) Account(id string) (Account, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.state.Accounts {
		if a.ID == id {
			return a, true
		}
	}
	return Account{}, false
}

func (s *Store) SaveBrief(b Brief) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Briefs[b.AccountID] = b
	return s.saveLocked()
}

func (s *Store) UpdateConclusion(accountID, conclusion string) (Brief, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.state.Briefs[accountID]
	if !ok {
		return Brief{}, false, nil
	}
	b.Conclusion = conclusion
	b.Edited = true
	s.state.Briefs[accountID] = b
	return b, true, s.saveLocked()
}

func (s *Store) TogglePin(accountID, itemID string) (Brief, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.state.Briefs[accountID]
	if !ok {
		return Brief{}, false, nil
	}
	found := false
	for i := range b.Items {
		if b.Items[i].ID == itemID {
			b.Items[i].Pinned = !b.Items[i].Pinned
			found = true
			break
		}
	}
	if !found {
		return Brief{}, false, nil
	}
	s.state.Briefs[accountID] = b
	return b, true, s.saveLocked()
}
