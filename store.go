package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Variant kinds produced from a source document.
const (
	KindSummary = "summary"
	KindSocial  = "social"
	KindEmail   = "email"
)

var VariantKinds = []string{KindSummary, KindSocial, KindEmail}

// Version is one immutable snapshot of a variant's content.
type Version struct {
	ID        string    `json:"id"`
	VariantID string    `json:"variantId"`
	Number    int       `json:"number"`
	Content   string    `json:"content"`
	Facts     []string  `json:"facts"`
	Note      string    `json:"note"` // e.g. "generated", "edited", "rollback of v2"
	CreatedAt time.Time `json:"createdAt"`
}

// Variant is a derived artifact (summary / social post / email intro).
type Variant struct {
	ID           string    `json:"id"`
	DocumentID   string    `json:"documentId"`
	Kind         string    `json:"kind"`
	SourceVer    int       `json:"sourceVer"` // source version it was last synced to
	Stale        bool      `json:"stale"`
	StaleReason  string    `json:"staleReason,omitempty"`
	CurrentVerID string    `json:"currentVerId"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// Document is the source content plus its shared facts.
type Document struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	Facts     []string  `json:"facts"`
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Store persists documents, variants and versions as JSON files.
type Store struct {
	dir       string
	mu        sync.Mutex
	documents map[string]*Document
	variants  map[string]*Variant
	versions  map[string][]*Version // variantID -> ordered versions
}

func NewStore(dir string) (*Store, error) {
	s := &Store{
		dir:       dir,
		documents: map[string]*Document{},
		variants:  map[string]*Variant{},
		versions:  map[string][]*Version{},
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	load := func(name string, v any) error {
		data, err := os.ReadFile(filepath.Join(s.dir, name))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		return json.Unmarshal(data, v)
	}
	if err := load("documents.json", &s.documents); err != nil {
		return err
	}
	if err := load("variants.json", &s.variants); err != nil {
		return err
	}
	return load("versions.json", &s.versions)
}

// saveLocked persists all state; caller must hold s.mu.
func (s *Store) saveLocked() error {
	write := func(name string, v any) error {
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
	if err := write("documents.json", s.documents); err != nil {
		return err
	}
	if err := write("variants.json", s.variants); err != nil {
		return err
	}
	return write("versions.json", s.versions)
}

func newID(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}

// --- Documents ---

func (s *Store) ListDocuments() []*Document {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Document, 0, len(s.documents))
	for _, d := range s.documents {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

func (s *Store) CreateDocument(title, content string) *Document {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	d := &Document{
		ID:        newID("doc"),
		Title:     title,
		Content:   content,
		Facts:     ExtractFacts(content),
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.documents[d.ID] = d
	return d
}

func (s *Store) GetDocument(id string) (*Document, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.documents[id]
	return d, ok
}

// UpdateDocument edits the source, bumps its version and flags stale variants.
func (s *Store) UpdateDocument(id, title, content string) (*Document, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.documents[id]
	if !ok {
		return nil, false
	}
	d.Title = title
	d.Content = content
	d.Facts = ExtractFacts(content)
	d.Version++
	d.UpdatedAt = time.Now()
	s.refreshStaleLocked(d)
	return d, true
}

func (s *Store) DeleteDocument(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.documents[id]; !ok {
		return false
	}
	delete(s.documents, id)
	for vid, v := range s.variants {
		if v.DocumentID == id {
			delete(s.variants, vid)
			delete(s.versions, vid)
		}
	}
	return true
}

// refreshStaleLocked recomputes stale flags for all variants of a document.
func (s *Store) refreshStaleLocked(d *Document) {
	for _, v := range s.variants {
		if v.DocumentID != d.ID {
			continue
		}
		stale, reason := computeStale(d, v, s.versions[v.ID])
		v.Stale = stale
		v.StaleReason = reason
	}
}

// computeStale decides whether a variant is out of sync with the source.
func computeStale(d *Document, v *Variant, vers []*Version) (bool, string) {
	if v.SourceVer < d.Version {
		return true, fmt.Sprintf("来源已更新到 v%d，此变体基于 v%d", d.Version, v.SourceVer)
	}
	var cur *Version
	for _, ver := range vers {
		if ver.ID == v.CurrentVerID {
			cur = ver
			break
		}
	}
	if cur == nil {
		return false, ""
	}
	if missing := MissingFacts(d.Facts, cur.Content); len(missing) > 0 {
		return true, fmt.Sprintf("缺少来源中的共用事实: %v", missing)
	}
	return false, ""
}
