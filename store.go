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

// Document 是一条可被筛选的资料。
type Document struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Author  string   `json:"author"`
	Tags    []string `json:"tags"`
	Date    string   `json:"date"` // YYYY-MM-DD
	Content string   `json:"content"`
}

// SavedFilter 是保存的筛选，可共享，源资料更新后重算。
type SavedFilter struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Query      string    `json:"query"`
	Tree       *Node     `json:"tree"`
	ShareToken string    `json:"share_token"`
	CreatedAt  time.Time `json:"created_at"`
	LastCount  int       `json:"last_count"`
	ComputedAt time.Time `json:"computed_at"`
}

type store struct {
	mu      sync.Mutex
	dir     string
	docs    []Document
	filters []*SavedFilter
}

func openStore(dir string) (*store, error) {
	s := &store{dir: dir}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := s.loadJSON("documents.json", &s.docs); err != nil {
		return nil, err
	}
	if err := s.loadJSON("filters.json", &s.filters); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *store) loadJSON(name string, v any) error {
	path := filepath.Join(s.dir, name)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, v)
}

func (s *store) saveJSON(name string, v any) error {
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

func (s *store) Documents() []Document {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Document, len(s.docs))
	copy(out, s.docs)
	return out
}

// AddDocument 追加资料，并重算所有已保存筛选的预计范围。
func (s *store) AddDocument(d Document) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.docs {
		if existing.ID == d.ID {
			return fmt.Errorf("资料 ID %q 已存在", d.ID)
		}
	}
	s.docs = append(s.docs, d)
	if err := s.saveJSON("documents.json", s.docs); err != nil {
		return err
	}
	s.recomputeLocked()
	return s.saveJSON("filters.json", s.filters)
}

// recomputeLocked 在源资料变化后重新计算每个保存筛选的命中数。
func (s *store) recomputeLocked() {
	for _, f := range s.filters {
		if f.Tree == nil {
			continue
		}
		matched, err := Apply(f.Tree, s.docs)
		if err != nil {
			continue
		}
		f.LastCount = len(matched)
		f.ComputedAt = time.Now()
	}
}

func (s *store) Filters() []*SavedFilter {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*SavedFilter, len(s.filters))
	copy(out, s.filters)
	return out
}

func (s *store) SaveFilter(f *SavedFilter) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	matched, err := Apply(f.Tree, s.docs)
	if err != nil {
		return err
	}
	f.LastCount = len(matched)
	f.ComputedAt = time.Now()
	f.CreatedAt = time.Now()
	s.filters = append(s.filters, f)
	return s.saveJSON("filters.json", s.filters)
}

func (s *store) DeleteFilter(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, f := range s.filters {
		if f.ID == id {
			s.filters = append(s.filters[:i], s.filters[i+1:]...)
			s.saveJSON("filters.json", s.filters)
			return true
		}
	}
	return false
}

func (s *store) FilterByID(id string) *SavedFilter {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range s.filters {
		if f.ID == id {
			return f
		}
	}
	return nil
}

func (s *store) FilterByToken(token string) *SavedFilter {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range s.filters {
		if f.ShareToken == token {
			return f
		}
	}
	return nil
}
