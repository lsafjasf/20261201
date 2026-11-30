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

type Message struct {
	Sender string `json:"sender"` // "customer" or "agent"
	Text   string `json:"text"`
	At     string `json:"at"`
}

type Commitment struct {
	Text     string `json:"text"`
	Resolved bool   `json:"resolved"`
}

type Issue struct {
	ID          string       `json:"id"`
	Customer    string       `json:"customer"`
	Product     string       `json:"product"`
	Title       string       `json:"title"`
	Messages    []Message    `json:"messages"`
	Commitments []Commitment `json:"commitments"`
	Status      string       `json:"status"` // "open" or "resolved"
	MergedInto  string       `json:"mergedInto,omitempty"`
	CreatedAt   string       `json:"createdAt"`
}

func (i *Issue) HasUnresolvedCommitments() bool {
	for _, c := range i.Commitments {
		if !c.Resolved {
			return true
		}
	}
	return false
}

type MergeRecord struct {
	ID        string   `json:"id"`
	PrimaryID string   `json:"primaryId"`
	MergedIDs []string `json:"mergedIds"`
	Reason    string   `json:"reason"`
	Active    bool     `json:"active"`
	CreatedAt string   `json:"createdAt"`
	SplitAt   string   `json:"splitAt,omitempty"`
}

type Store struct {
	mu     sync.Mutex
	dir    string
	issues map[string]*Issue
	merges map[string]*MergeRecord
	seq    int
}

func NewStore(dir string) (*Store, error) {
	s := &Store{
		dir:    dir,
		issues: map[string]*Issue{},
		merges: map[string]*MergeRecord{},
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
	if b, err := os.ReadFile(filepath.Join(s.dir, "issues.json")); err == nil {
		var list []*Issue
		if err := json.Unmarshal(b, &list); err != nil {
			return fmt.Errorf("issues.json: %w", err)
		}
		for _, i := range list {
			s.issues[i.ID] = i
		}
	}
	if b, err := os.ReadFile(filepath.Join(s.dir, "merges.json")); err == nil {
		var list []*MergeRecord
		if err := json.Unmarshal(b, &list); err != nil {
			return fmt.Errorf("merges.json: %w", err)
		}
		for _, m := range list {
			s.merges[m.ID] = m
		}
	}
	if b, err := os.ReadFile(filepath.Join(s.dir, "seq.json")); err == nil {
		_ = json.Unmarshal(b, &s.seq)
	}
	return nil
}

func (s *Store) saveLocked() error {
	issues := make([]*Issue, 0, len(s.issues))
	for _, i := range s.issues {
		issues = append(issues, i)
	}
	merges := make([]*MergeRecord, 0, len(s.merges))
	for _, m := range s.merges {
		merges = append(merges, m)
	}
	if err := writeJSON(filepath.Join(s.dir, "issues.json"), issues); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(s.dir, "merges.json"), merges); err != nil {
		return err
	}
	return writeJSON(filepath.Join(s.dir, "seq.json"), s.seq)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *Store) nextIDLocked(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s-%04d", prefix, s.seq)
}

func now() string { return time.Now().Format(time.RFC3339) }

var ErrNotFound = errors.New("not found")
