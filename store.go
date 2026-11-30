package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Paragraph struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type Chapter struct {
	ID         string      `json:"id"`
	Title      string      `json:"title"`
	Paragraphs []Paragraph `json:"paragraphs"`
}

type Document struct {
	ID       string    `json:"id"`
	Project  string    `json:"project"`
	Title    string    `json:"title"`
	Version  int       `json:"version"`
	Chapters []Chapter `json:"chapters"`
}

type Explanation struct {
	ID            string    `json:"id"`
	Term          string    `json:"term"`
	DocID         string    `json:"docId"`
	Project       string    `json:"project"`
	DocTitle      string    `json:"docTitle"`
	ChapterID     string    `json:"chapterId"`
	ChapterTitle  string    `json:"chapterTitle"`
	ParagraphID   string    `json:"paragraphId"`
	DocVersion    int       `json:"docVersion"`
	ParagraphHash uint64    `json:"paragraphHash"`
	Definition    string    `json:"definition"`
	Source        string    `json:"source"`
	Pinned        bool      `json:"pinned"`
	Stale         bool      `json:"stale"`
	CreatedAt     time.Time `json:"createdAt"`
}

type Store struct {
	mu           sync.Mutex
	dir          string
	Documents    []Document
	Explanations []Explanation
	seq          int
}

func hashText(s string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(s))
	return h.Sum64()
}

func LoadStore(dir string) (*Store, error) {
	s := &Store{dir: dir}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if data, err := os.ReadFile(filepath.Join(dir, "documents.json")); err == nil {
		if err := json.Unmarshal(data, &s.Documents); err != nil {
			return nil, fmt.Errorf("documents.json: %w", err)
		}
	}
	if data, err := os.ReadFile(filepath.Join(dir, "explanations.json")); err == nil {
		if err := json.Unmarshal(data, &s.Explanations); err != nil {
			return nil, fmt.Errorf("explanations.json: %w", err)
		}
	}
	if len(s.Documents) == 0 {
		s.Documents = seedDocuments()
		if err := s.saveLocked("documents.json", s.Documents); err != nil {
			return nil, err
		}
	}
	for _, e := range s.Explanations {
		var n int
		if _, err := fmt.Sscanf(e.ID, "exp-%d", &n); err == nil && n > s.seq {
			s.seq = n
		}
	}
	return s, nil
}

func (s *Store) saveLocked(name string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.dir, name), data, 0o644)
}

func (s *Store) findDocumentLocked(docID string) (*Document, error) {
	for i := range s.Documents {
		if s.Documents[i].ID == docID {
			return &s.Documents[i], nil
		}
	}
	return nil, errors.New("document not found")
}

func findParagraph(doc *Document, paragraphID string) (*Chapter, *Paragraph, error) {
	for ci := range doc.Chapters {
		for pi := range doc.Chapters[ci].Paragraphs {
			if doc.Chapters[ci].Paragraphs[pi].ID == paragraphID {
				return &doc.Chapters[ci], &doc.Chapters[ci].Paragraphs[pi], nil
			}
		}
	}
	return nil, nil, errors.New("paragraph not found")
}
