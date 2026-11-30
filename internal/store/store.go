// Package store 负责 JSON 文件持久化：读入内存，写时先落临时文件再原子替换。
package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"leadscore/internal/domain"
)

var ErrNotFound = errors.New("记录不存在")

type Store struct {
	path string
	db   *domain.DB
	mu   sync.RWMutex
}

// Open 打开数据文件；不存在时返回带默认配置的空库。
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		s.db = &domain.DB{Config: domain.Config{DriftThreshold: 15}}
		if err := s.persist(); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	default:
		var db domain.DB
		if err := json.Unmarshal(data, &db); err != nil {
			return nil, err
		}
		if db.Config.DriftThreshold == 0 {
			db.Config.DriftThreshold = 15
		}
		s.db = &db
	}
	return s, nil
}

// Read 在锁内执行只读操作。
func (s *Store) Read(fn func(db *domain.DB)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.db)
}

// Write 在锁内执行修改操作并持久化。
func (s *Store) Write(fn func(db *domain.DB) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(s.db); err != nil {
		return err
	}
	return s.persist()
}

func (s *Store) persist() error {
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
