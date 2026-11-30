package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ErrNotFound 表示实体不存在。
var ErrNotFound = errors.New("record not found")

// Store 基于 JSON 文件的数据存储，所有操作通过同一把锁串行化。
type Store struct {
	mu  sync.Mutex
	dir string
}

// New 打开（必要时创建）数据目录。
func New(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "documents"), 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dir, "comparisons"), 0o755); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

func (s *Store) writeJSON(rel string, v any) error {
	path := filepath.Join(s.dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *Store) readJSON(rel string, v any) error {
	data, err := os.ReadFile(filepath.Join(s.dir, rel))
	if err != nil {
		if os.IsNotExist(err) {
			return ErrNotFound
		}
		return err
	}
	return json.Unmarshal(data, v)
}

// SaveDocument 写入或更新一份文档。
func (s *Store) SaveDocument(doc *Document) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if doc.CreatedAt.IsZero() {
		doc.CreatedAt = time.Now()
	}
	return s.writeJSON(filepath.Join("documents", doc.ID+".json"), doc)
}

// GetDocument 读取一份文档。
func (s *Store) GetDocument(id string) (*Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var doc Document
	if err := s.readJSON(filepath.Join("documents", id+".json"), &doc); err != nil {
		return nil, err
	}
	return &doc, nil
}

// ListDocuments 按创建时间倒序返回全部文档。
func (s *Store) ListDocuments() ([]*Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(filepath.Join(s.dir, "documents"))
	if err != nil {
		return nil, err
	}
	docs := make([]*Document, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		var doc Document
		if err := s.readJSON(filepath.Join("documents", entry.Name()), &doc); err != nil {
			continue
		}
		docs = append(docs, &doc)
	}
	sort.Slice(docs, func(i, j int) bool {
		return docs[i].CreatedAt.After(docs[j].CreatedAt)
	})
	return docs, nil
}

// SaveComparison 写入或更新一次对照结果。
func (s *Store) SaveComparison(cmp *Comparison) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cmp.CreatedAt.IsZero() {
		cmp.CreatedAt = time.Now()
	}
	return s.writeJSON(filepath.Join("comparisons", cmp.ID+".json"), cmp)
}

// GetComparison 读取一次对照结果。
func (s *Store) GetComparison(id string) (*Comparison, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var cmp Comparison
	if err := s.readJSON(filepath.Join("comparisons", id+".json"), &cmp); err != nil {
		return nil, err
	}
	return &cmp, nil
}

// ListComparisons 按创建时间倒序返回全部对照记录。
func (s *Store) ListComparisons() ([]*Comparison, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(filepath.Join(s.dir, "comparisons"))
	if err != nil {
		return nil, err
	}
	list := make([]*Comparison, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		var cmp Comparison
		if err := s.readJSON(filepath.Join("comparisons", entry.Name()), &cmp); err != nil {
			continue
		}
		list = append(list, &cmp)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].CreatedAt.After(list[j].CreatedAt)
	})
	return list, nil
}

// NewID 生成带前缀的标识。
func NewID(prefix string) string {
	return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
}
