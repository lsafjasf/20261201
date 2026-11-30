package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Document 是资料库中的一条资料。
type Document struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Topic       string    `json:"topic"`
	Source      string    `json:"source"`
	URL         string    `json:"url"`
	PublishedAt time.Time `json:"publishedAt"`
	Paragraphs  []string  `json:"paragraphs"`
}

// Feedback 记录用户对某条资料的操作状态。
type Feedback struct {
	Pinned     bool      `json:"pinned"`
	Ignored    bool      `json:"ignored"`
	Irrelevant bool      `json:"irrelevant"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// Store 以 JSON 文件持久化全部状态。
type Store struct {
	mu       sync.Mutex
	dir      string
	Docs     []Document          `json:"docs"`
	Reads    []string            `json:"reads"` // 已读文档 ID，按时间顺序
	Feedback map[string]Feedback `json:"feedback"`
}

func OpenStore(dir string) (*Store, error) {
	s := &Store{dir: dir, Feedback: map[string]Feedback{}}
	if err := s.load("docs.json", &s.Docs); err != nil {
		return nil, err
	}
	if err := s.load("reads.json", &s.Reads); err != nil {
		return nil, err
	}
	if err := s.load("feedback.json", &s.Feedback); err != nil {
		return nil, err
	}
	if s.Feedback == nil {
		s.Feedback = map[string]Feedback{}
	}
	return s, nil
}

func (s *Store) load(name string, v any) error {
	path := filepath.Join(s.dir, name)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", name, err)
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, v)
}

func (s *Store) saveLocked(name string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, name+".tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, name))
}

// SeedDocs 仅在文档库为空时写入种子数据。
func (s *Store) SeedDocs(docs []Document) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.Docs) > 0 {
		return nil
	}
	s.Docs = docs
	return s.saveLocked("docs.json", s.Docs)
}

// MarkRead 将文档标记为已读（幂等，保持时间顺序）。
func (s *Store) MarkRead(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.Reads {
		if r == id {
			return nil
		}
	}
	s.Reads = append(s.Reads, id)
	return s.saveLocked("reads.json", s.Reads)
}

// SetFeedback 更新某条资料的反馈状态并立即持久化。
func (s *Store) SetFeedback(id string, mutate func(*Feedback)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	fb := s.Feedback[id]
	mutate(&fb)
	fb.UpdatedAt = time.Now()
	if !fb.Pinned && !fb.Ignored && !fb.Irrelevant {
		delete(s.Feedback, id)
	} else {
		s.Feedback[id] = fb
	}
	return s.saveLocked("feedback.json", s.Feedback)
}

// Snapshot 返回推荐计算所需的只读快照。
func (s *Store) Snapshot() (docs []Document, reads []string, feedback map[string]Feedback) {
	s.mu.Lock()
	defer s.mu.Unlock()
	docs = append([]Document(nil), s.Docs...)
	reads = append([]string(nil), s.Reads...)
	feedback = make(map[string]Feedback, len(s.Feedback))
	for k, v := range s.Feedback {
		feedback[k] = v
	}
	return docs, reads, feedback
}

func (s *Store) docByID(id string) *Document {
	for i := range s.Docs {
		if s.Docs[i].ID == id {
			return &s.Docs[i]
		}
	}
	return nil
}
