package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"ticketdispatch/internal/domain"
)

type State struct {
	Teams   []domain.Team   `json:"teams"`
	Tickets []domain.Ticket `json:"tickets"`
	History domain.History  `json:"history"`
}

type Store struct {
	mu      sync.RWMutex
	dataDir string
	state   State
}

func Open(dataDir string) (*Store, error) {
	state, err := load(dataDir)
	if err != nil {
		return nil, err
	}
	return &Store{dataDir: dataDir, state: state}, nil
}

func (s *Store) Snapshot() State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneState(s.state)
}

func (s *Store) Update(change func(*State) error) (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := cloneState(s.state)
	if err := change(&next); err != nil {
		return cloneState(s.state), err
	}
	if err := save(s.dataDir, next); err != nil {
		return cloneState(s.state), err
	}
	s.state = next
	return cloneState(next), nil
}

func load(dataDir string) (State, error) {
	var state State
	if err := readJSON(filepath.Join(dataDir, "teams.json"), &state.Teams); err != nil {
		return State{}, err
	}
	if err := readJSON(filepath.Join(dataDir, "tickets.json"), &state.Tickets); err != nil {
		return State{}, err
	}
	if err := readJSON(filepath.Join(dataDir, "history.json"), &state.History); err != nil {
		return State{}, err
	}
	return state, nil
}

func save(dataDir string, state State) error {
	files := []struct {
		name string
		data any
	}{
		{name: "teams.json", data: state.Teams},
		{name: "tickets.json", data: state.Tickets},
		{name: "history.json", data: state.History},
	}

	for _, file := range files {
		if err := writeAtomic(filepath.Join(dataDir, file.name), file.data); err != nil {
			return fmt.Errorf("save %s: %w", file.name, err)
		}
	}
	return nil
}

func readJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	return nil
}

func writeAtomic(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	temp, err := os.CreateTemp(filepath.Dir(path), ".dispatch-*.tmp")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)

	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, path)
}

func cloneState(state State) State {
	data, err := json.Marshal(state)
	if err != nil {
		panic(fmt.Sprintf("clone state: %v", err))
	}
	var cloned State
	if err := json.Unmarshal(data, &cloned); err != nil {
		panic(fmt.Sprintf("clone state: %v", err))
	}
	return cloned
}

var ErrNotFound = errors.New("not found")
