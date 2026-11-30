package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Store 基于 JSON 文件的持久化存储。
type Store struct {
	mu        sync.Mutex
	dir       string
	Contracts []Contract   `json:"contracts"`
	Plans     []RenewalPlan `json:"plans"`
	Tasks     []Task       `json:"tasks"`
	Events    []Event      `json:"events"`
	seq       int
}

func OpenStore(dir string) (*Store, error) {
	s := &Store{dir: dir}
	path := filepath.Join(dir, "db.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		seedMock(s)
		return s, s.saveLocked()
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, s); err != nil {
		return nil, fmt.Errorf("解析 %s 失败: %w", path, err)
	}
	return s, nil
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, "db.json.tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, "db.json"))
}

func (s *Store) nextID(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s-%04d", prefix, s.seq)
}

func (s *Store) logLocked(typ, msg string) {
	s.Events = append(s.Events, Event{Time: nowISO(), Type: typ, Message: msg})
}

func (s *Store) findContractLocked(id string) *Contract {
	for i := range s.Contracts {
		if s.Contracts[i].ID == id {
			return &s.Contracts[i]
		}
	}
	return nil
}

func (s *Store) findTaskLocked(id string) *Task {
	for i := range s.Tasks {
		if s.Tasks[i].ID == id {
			return &s.Tasks[i]
		}
	}
	return nil
}
