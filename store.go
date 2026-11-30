package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// jsonStore 负责 Store 的加载与原子保存。
type jsonStore struct {
	mu   sync.Mutex
	path string
	data Store
}

func openStore(path string) (*jsonStore, error) {
	s := &jsonStore{path: path}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.data = Store{}
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &s.data); err != nil {
		return nil, fmt.Errorf("解析 %s 失败: %w", path, err)
	}
	return s, nil
}

// save 先写临时文件再重命名，避免写一半损坏数据。
func (s *jsonStore) saveLocked() error {
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Clean(s.path))
}

func (s *jsonStore) findDecision(id string) *Decision {
	for i := range s.data.Decisions {
		if s.data.Decisions[i].ID == id {
			return &s.data.Decisions[i]
		}
	}
	return nil
}

func (s *jsonStore) findEvent(id string) *DecisionEvent {
	for i := range s.data.Events {
		if s.data.Events[i].ID == id {
			return &s.data.Events[i]
		}
	}
	return nil
}

func (s *jsonStore) findSource(id string) *Source {
	for i := range s.data.Sources {
		if s.data.Sources[i].ID == id {
			return &s.data.Sources[i]
		}
	}
	return nil
}
