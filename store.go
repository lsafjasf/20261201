package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Document is a translated markdown document with aligned segments.
type Document struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Direction string    `json:"direction"` // zh-en or en-zh
	Source    string    `json:"source"`
	Segments  []Segment `json:"segments"`
	Glossary  []Term    `json:"glossary"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// DocSummary is the list view of a document.
type DocSummary struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Direction    string    `json:"direction"`
	SegmentCount int       `json:"segmentCount"`
	PendingCount int       `json:"pendingCount"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// Store persists documents in a single JSON file.
type Store struct {
	mu   sync.Mutex
	path string
	docs map[string]*Document
}

type storeFile struct {
	Documents map[string]*Document `json:"documents"`
}

func OpenStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{path: filepath.Join(dir, "documents.json"), docs: map[string]*Document{}}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var f storeFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	if f.Documents != nil {
		s.docs = f.Documents
	}
	return s, nil
}

func (s *Store) saveLocked() error {
	tmp := s.path + ".tmp"
	data, err := json.MarshalIndent(storeFile{Documents: s.docs}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) List() []DocSummary {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]DocSummary, 0, len(s.docs))
	for _, d := range s.docs {
		pending := 0
		for _, seg := range d.Segments {
			if seg.Status == "pending" {
				pending++
			}
		}
		out = append(out, DocSummary{
			ID: d.ID, Title: d.Title, Direction: d.Direction,
			SegmentCount: len(d.Segments), PendingCount: pending,
			UpdatedAt: d.UpdatedAt,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out
}

func (s *Store) Get(id string) (*Document, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.docs[id]
	return d, ok
}

func (s *Store) Put(d *Document) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d.UpdatedAt = time.Now()
	s.docs[d.ID] = d
	return s.saveLocked()
}

func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.docs, id)
	return s.saveLocked()
}
