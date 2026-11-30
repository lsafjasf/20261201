package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"eventprep/internal/domain"
)

var ErrNotFound = errors.New("run not found")

type fileData struct {
	Version int           `json:"version"`
	Runs    []*domain.Run `json:"runs"`
}

type Store struct {
	mu   sync.RWMutex
	path string
	runs map[string]*domain.Run
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}

	s := &Store{path: path, runs: make(map[string]*domain.Run)}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := s.persistLocked(); err != nil {
			return nil, err
		}
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read run store: %w", err)
	}

	var data fileData
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &data); err != nil {
			return nil, fmt.Errorf("decode run store: %w", err)
		}
	}
	for _, run := range data.Runs {
		if run == nil || run.ID == "" {
			continue
		}
		s.runs[run.ID] = run
	}
	return s, nil
}

func (s *Store) Get(id string) (*domain.Run, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	run, ok := s.runs[id]
	if !ok {
		return nil, ErrNotFound
	}
	return cloneRun(run)
}

func (s *Store) List() ([]*domain.Run, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	runs := make([]*domain.Run, 0, len(s.runs))
	for _, run := range s.runs {
		cloned, err := cloneRun(run)
		if err != nil {
			return nil, err
		}
		runs = append(runs, cloned)
	}
	sort.Slice(runs, func(i, j int) bool {
		return runs[i].UpdatedAt.After(runs[j].UpdatedAt)
	})
	return runs, nil
}

func (s *Store) Upsert(run *domain.Run) error {
	if run == nil || run.ID == "" {
		return errors.New("run id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cloned, err := cloneRun(run)
	if err != nil {
		return err
	}
	s.runs[run.ID] = cloned
	return s.persistLocked()
}

func (s *Store) persistLocked() error {
	data := fileData{Version: 1, Runs: make([]*domain.Run, 0, len(s.runs))}
	for _, run := range s.runs {
		data.Runs = append(data.Runs, run)
	}
	sort.Slice(data.Runs, func(i, j int) bool {
		return data.Runs[i].CreatedAt.Before(data.Runs[j].CreatedAt)
	})

	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("encode run store: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return fmt.Errorf("write run store: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("replace run store: %w", err)
	}
	return nil
}

func cloneRun(run *domain.Run) (*domain.Run, error) {
	raw, err := json.Marshal(run)
	if err != nil {
		return nil, fmt.Errorf("clone run: %w", err)
	}
	var cloned domain.Run
	if err := json.Unmarshal(raw, &cloned); err != nil {
		return nil, fmt.Errorf("clone run: %w", err)
	}
	return &cloned, nil
}
