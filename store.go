package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Storage 负责 Store 的 JSON 文件读写，带互斥锁保证并发安全。
type Storage struct {
	mu   sync.Mutex
	path string
	data Store
}

func OpenStorage(dir string) (*Storage, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Storage{path: filepath.Join(dir, "store.json")}
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.data = Store{NextVerID: 1}
		return s, s.saveLocked()
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &s.data); err != nil {
		return nil, fmt.Errorf("解析 %s 失败: %w", s.path, err)
	}
	if s.data.NextVerID == 0 {
		s.data.NextVerID = 1
	}
	return s, nil
}

func (s *Storage) saveLocked() error {
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Snapshot 返回当前状态的深拷贝（通过 JSON 往返实现）。
func (s *Storage) Snapshot() Store {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, _ := json.Marshal(s.data)
	var cp Store
	_ = json.Unmarshal(raw, &cp)
	return cp
}

// Update 在持锁状态下修改状态并落盘。
func (s *Storage) Update(fn func(*Store) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(&s.data); err != nil {
		return err
	}
	return s.saveLocked()
}
