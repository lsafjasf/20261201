package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"citationdesk/internal/domain"
)

type Store struct {
	mu       sync.RWMutex
	path     string
	seedPath string
	state    domain.Workspace
}

func Open(path, seedPath string) (*Store, error) {
	if path == "" {
		return nil, errors.New("state path is required")
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		seed, readErr := os.ReadFile(seedPath)
		if readErr != nil {
			return nil, fmt.Errorf("read seed: %w", readErr)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, fmt.Errorf("create data dir: %w", err)
		}
		if err := os.WriteFile(path, seed, 0o644); err != nil {
			return nil, fmt.Errorf("initialize state: %w", err)
		}
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read state: %w", err)
	}
	var state domain.Workspace
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("decode state: %w", err)
	}
	return &Store{path: path, seedPath: seedPath, state: state}, nil
}

func (s *Store) View() domain.Workspace {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return clone(s.state)
}

func (s *Store) Mutate(fn func(*domain.Workspace) error) (domain.Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := clone(s.state)
	if err := fn(&next); err != nil {
		return domain.Workspace{}, err
	}
	if err := s.write(next); err != nil {
		return domain.Workspace{}, err
	}
	s.state = next
	return clone(next), nil
}

func (s *Store) Reset() (domain.Workspace, error) {
	data, err := os.ReadFile(s.seedPath)
	if err != nil {
		return domain.Workspace{}, fmt.Errorf("read seed: %w", err)
	}
	var state domain.Workspace
	if err := json.Unmarshal(data, &state); err != nil {
		return domain.Workspace{}, fmt.Errorf("decode seed: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.write(state); err != nil {
		return domain.Workspace{}, err
	}
	s.state = state
	return clone(state), nil
}

func (s *Store) write(state domain.Workspace) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".state-*.json")
	if err != nil {
		return fmt.Errorf("create temp state: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write state: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync state: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close state: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("replace state: %w", err)
	}
	return nil
}

func clone(state domain.Workspace) domain.Workspace {
	data, _ := json.Marshal(state)
	var copyState domain.Workspace
	_ = json.Unmarshal(data, &copyState)
	return copyState
}
