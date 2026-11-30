package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"summaryapp/internal/model"
)

// ErrNotFound 数据不存在。
var ErrNotFound = errors.New("record not found")

// dbFile 是磁盘上的持久化结构。
type dbFile struct {
	Article    model.Article     `json:"article"`
	Operations []model.Operation `json:"operations"`
	Seq        int               `json:"seq"`
}

// Store 基于单个 JSON 文件的线程安全存储。
type Store struct {
	mu   sync.Mutex
	path string
	db   dbFile
}

// Open 读取数据文件；文件不存在时用 seed 初始化并落盘。
func Open(path string, seed model.Article) (*Store, error) {
	s := &Store{path: path}
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(data, &s.db); err != nil {
			return nil, err
		}
		if s.db.Operations == nil {
			s.db.Operations = []model.Operation{}
		}
	case errors.Is(err, os.ErrNotExist):
		s.db = dbFile{Article: seed, Operations: []model.Operation{}, Seq: 0}
		if err := s.persistLocked(); err != nil {
			return nil, err
		}
	default:
		return nil, err
	}
	return s, nil
}

// persistLocked 先写临时文件再重命名，避免写入中途损坏数据。
func (s *Store) persistLocked() error {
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

// Snapshot 返回文章的深拷贝，调用方可安全读取。
func (s *Store) Snapshot() model.Article {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneArticle(s.db.Article)
}

// Operations 返回操作日志副本。
func (s *Store) Operations() []model.Operation {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]model.Operation, len(s.db.Operations))
	copy(out, s.db.Operations)
	return out
}

// Mutate 在锁内执行修改函数，返回后原子落盘。
func (s *Store) Mutate(fn func(article *model.Article, log func(kind model.OpKind, length model.SummaryLen, msg string))) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	article := cloneArticle(s.db.Article)
	log := func(kind model.OpKind, length model.SummaryLen, msg string) {
		s.db.Seq++
		s.db.Operations = append(s.db.Operations, model.Operation{
			ID: s.db.Seq, Kind: kind, Length: length, Message: msg,
			At: nowText(),
		})
	}
	fn(&article, log)
	s.db.Article = article
	return s.persistLocked()
}

func cloneArticle(in model.Article) model.Article {
	data, _ := json.Marshal(in)
	var out model.Article
	_ = json.Unmarshal(data, &out)
	if out.Summaries == nil {
		out.Summaries = map[model.SummaryLen]*model.Summary{}
	}
	return out
}
