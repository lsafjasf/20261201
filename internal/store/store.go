package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"freshness/internal/domain"
)

var ErrNotFound = errors.New("resource not found")

// Store 用单个 JSON 文件持久化全部数据，所有读写经互斥锁串行化，
// 写入采用「临时文件 + 原子重命名」避免半写损坏。
type Store struct {
	path string
	mu   sync.Mutex
	data domain.StoreFile
}

// Load 打开数据文件；文件不存在时写入内置种子数据。
func Load(path string) (*Store, error) {
	s := &Store{path: path}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.data = seed()
		if err := s.persistLocked(); err != nil {
			return nil, err
		}
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &s.data); err != nil {
		return nil, fmt.Errorf("解析数据文件失败: %w", err)
	}
	if s.data.NextAuditID == 0 {
		s.data.NextAuditID = len(s.data.Audit) + 1
	}
	return s, nil
}

func (s *Store) persistLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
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

// Snapshot 返回数据的深拷贝，调用方在锁外读取也安全。
func (s *Store) Snapshot() domain.StoreFile {
	s.mu.Lock()
	defer s.mu.Unlock()
	return clone(s.data)
}

func clone(in domain.StoreFile) domain.StoreFile {
	out := in
	if in.Entries != nil {
		out.Entries = append([]domain.Entry(nil), in.Entries...)
	} else {
		out.Entries = []domain.Entry{}
	}
	if in.Sources != nil {
		out.Sources = append([]domain.Source(nil), in.Sources...)
	} else {
		out.Sources = []domain.Source{}
	}
	if in.Audit != nil {
		out.Audit = append([]domain.AuditEvent(nil), in.Audit...)
	} else {
		out.Audit = []domain.AuditEvent{}
	}
	return out
}

// Mutate 在锁内执行修改函数，函数返回错误则放弃持久化。
func (s *Store) Mutate(fn func(data *domain.StoreFile) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(&s.data); err != nil {
		return err
	}
	return s.persistLocked()
}

// AppendAudit 追加一条状态变化日志并返回带 ID 的事件。
func (s *Store) AppendAuditLocked(ev domain.AuditEvent) domain.AuditEvent {
	ev.ID = s.data.NextAuditID
	s.data.NextAuditID++
	s.data.Audit = append(s.data.Audit, ev)
	return ev
}

// FindEntry 在快照中查找条目。
func FindEntry(data *domain.StoreFile, id string) (int, *domain.Entry) {
	for i := range data.Entries {
		if data.Entries[i].ID == id {
			return i, &data.Entries[i]
		}
	}
	return -1, nil
}

// FindSource 在快照中查找来源。
func FindSource(data *domain.StoreFile, id string) (int, *domain.Source) {
	for i := range data.Sources {
		if data.Sources[i].ID == id {
			return i, &data.Sources[i]
		}
	}
	return -1, nil
}
