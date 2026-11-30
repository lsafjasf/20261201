package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"followup/internal/models"
)

var ErrNotFound = errors.New("record not found")

// Store 基于单个 JSON 文件的并发安全存储。
type Store struct {
	mu   sync.RWMutex
	path string
	data models.StoreData
}

// Open 打开数据文件；文件不存在时用 seed 初始化并落盘。
func Open(dir string, seed models.StoreData) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "store.json")
	s := &Store{path: path}
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(raw, &s.data); err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
	case os.IsNotExist(err):
		s.data = clone(seed)
		if err := s.persistLocked(); err != nil {
			return nil, err
		}
	default:
		return nil, err
	}
	return s, nil
}

// Reset 用 seed 覆盖当前数据并落盘（演示用）。
func (s *Store) Reset(seed models.StoreData) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data = clone(seed)
	return s.persistLocked()
}

func (s *Store) persistLocked() error {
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

// Snapshot 返回数据的深拷贝。
func (s *Store) Snapshot() models.StoreData {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return clone(s.data)
}

// Mutate 在写锁内执行变更函数并原子落盘。
func (s *Store) Mutate(fn func(d *models.StoreData) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(&s.data); err != nil {
		return err
	}
	return s.persistLocked()
}

// NextID 根据同类型已有 ID 的数字后缀生成下一个 ID，如 sug-3。
func NextID(prefix string, existing []string) string {
	max := 0
	for _, id := range existing {
		var n int
		if _, err := fmt.Sscanf(id, prefix+"-%d", &n); err == nil && n > max {
			max = n
		}
	}
	return prefix + "-" + strconv.Itoa(max+1)
}

func clone(d models.StoreData) models.StoreData {
	raw, err := json.Marshal(d)
	if err != nil {
		panic(err)
	}
	var out models.StoreData
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(err)
	}
	return out
}
