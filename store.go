package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Store 基于单个 JSON 文件的存储，带互斥锁保证并发安全。
type Store struct {
	mu   sync.Mutex
	path string
	db   DB
}

func OpenStore(path string) (*Store, error) {
	s := &Store{path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.db = DB{}
		return s, s.saveLocked()
	}
	if err != nil {
		return nil, err
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &s.db); err != nil {
			return nil, fmt.Errorf("解析数据文件失败: %w", err)
		}
	}
	return s, nil
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.db, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// View 在持锁状态下读取数据。
func (s *Store) View(fn func(*DB)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.db)
}

// Update 在持锁状态下修改数据并落盘。
func (s *Store) Update(fn func(*DB) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(&s.db); err != nil {
		return err
	}
	return s.saveLocked()
}

func findTag(db *DB, id string) *Tag {
	for i := range db.Tags {
		if db.Tags[i].ID == id {
			return &db.Tags[i]
		}
	}
	return nil
}

func findArticle(db *DB, id string) *Article {
	for i := range db.Articles {
		if db.Articles[i].ID == id {
			return &db.Articles[i]
		}
	}
	return nil
}

var errNotFound = errors.New("记录不存在")
