// Package store persists documents, paragraphs and chat sessions as JSON files.
// It uses only the Go standard library and is safe for concurrent use.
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

// ErrNotFound is returned when a requested entity does not exist.
var ErrNotFound = errors.New("not found")

// Paragraph is one retrievable, citable block of a document version.
type Paragraph struct {
	ID        string    `json:"id"`
	Index     int       `json:"index"`
	Heading   string    `json:"heading"`
	Text      string    `json:"text"`
	CharStart int       `json:"charStart"` // rune offset inside Document.Content
	CharEnd   int       `json:"charEnd"`   // rune offset inside Document.Content
	CreatedAt time.Time `json:"createdAt"`
}

// Document is one versioned knowledge-base file.
type Document struct {
	ID          string      `json:"id"`
	Filename    string      `json:"filename"`
	ContentType string      `json:"contentType"`
	Version     int         `json:"version"`
	Content     string      `json:"content"`
	Paragraphs  []Paragraph `json:"paragraphs"`
	UploadedAt  time.Time   `json:"uploadedAt"`
	UpdatedAt   time.Time   `json:"updatedAt"`
}

// Citation points at a paragraph of a specific document version.
type Citation struct {
	DocumentID  string `json:"documentId"`
	Filename    string `json:"filename"`
	Version     int    `json:"version"`
	ParagraphID string `json:"paragraphId"`
	Index       int    `json:"index"`
	Heading     string `json:"heading"`
	Snippet     string `json:"snippet"`
	CharStart   int    `json:"charStart"`
	CharEnd     int    `json:"charEnd"`
	Expired     bool   `json:"expired"`
}

// Message is one chat turn.
type Message struct {
	Role         string     `json:"role"`
	Text         string     `json:"text"`
	Citations    []Citation `json:"citations,omitempty"`
	Insufficient bool       `json:"insufficient,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
}

// Session is a continuous, follow-up conversation.
type Session struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Messages  []Message `json:"messages"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// DB is the JSON-file backed knowledge base.
type DB struct {
	mu       sync.RWMutex
	dir      string
	dataFile string
	docs     map[string]*Document
	sessions map[string]*Session
	docSeq   int
	sessSeq  int
}

type persisted struct {
	DocSeq    int                  `json:"docSeq"`
	SessSeq   int                  `json:"sessSeq"`
	Documents map[string]*Document `json:"documents"`
	Sessions  map[string]*Session  `json:"sessions"`
}

// Open loads (or initializes) the JSON database inside dir.
func Open(dir string) (*DB, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	db := &DB{
		dir:      dir,
		dataFile: filepath.Join(dir, "kb.json"),
		docs:     map[string]*Document{},
		sessions: map[string]*Session{},
	}
	raw, err := os.ReadFile(db.dataFile)
	switch {
	case err == nil:
		var p persisted
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, fmt.Errorf("parse %s: %w", db.dataFile, err)
		}
		if p.Documents != nil {
			db.docs = p.Documents
		}
		if p.Sessions != nil {
			db.sessions = p.Sessions
		}
		db.docSeq, db.sessSeq = p.DocSeq, p.SessSeq
	case errors.Is(err, os.ErrNotExist):
		if err := db.flushLocked(); err != nil {
			return nil, err
		}
	default:
		return nil, err
	}
	return db, nil
}

func (db *DB) flushLocked() error {
	p := persisted{
		DocSeq:    db.docSeq,
		SessSeq:   db.sessSeq,
		Documents: db.docs,
		Sessions:  db.sessions,
	}
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	tmp := db.dataFile + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, db.dataFile)
}

func nextID(prefix string, seq int) string {
	return fmt.Sprintf("%s_%d", prefix, seq)
}

func truncateTitle(s string) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > 24 {
		return string(r[:24]) + "…"
	}
	return s
}

// ListDocuments returns all documents ordered by upload time.
func (db *DB) ListDocuments() []*Document {
	db.mu.RLock()
	defer db.mu.RUnlock()
	out := make([]*Document, 0, len(db.docs))
	for _, d := range db.docs {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].UploadedAt.Before(out[j].UploadedAt)
	})
	return out
}

// GetDocument returns one document.
func (db *DB) GetDocument(id string) (*Document, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	d, ok := db.docs[id]
	if !ok {
		return nil, ErrNotFound
	}
	return d, nil
}
