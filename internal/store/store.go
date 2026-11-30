package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"notemerger/internal/domain"
)

var ErrNotFound = errors.New("resource not found")

// Store 以单个 JSON 文件承载全部数据，进程内用读写锁保护。
type Store struct {
	mu   sync.RWMutex
	path string
	db   domain.DB
}

func New(path string) *Store {
	return &Store{path: path}
}

func (s *Store) Load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			s.db = domain.DB{Notes: seedNotes()}
			return s.persistLocked()
		}
		return err
	}
	if len(data) == 0 {
		s.db = domain.DB{Notes: seedNotes()}
		return s.persistLocked()
	}
	if err := json.Unmarshal(data, &s.db); err != nil {
		return fmt.Errorf("parse %s: %w", s.path, err)
	}
	if s.db.Notes == nil {
		s.db.Notes = []domain.Note{}
	}
	if s.db.Merges == nil {
		s.db.Merges = []domain.Merge{}
	}
	normalizeSlices(&s.db)
	return nil
}

// normalizeSlices 保证所有切片非 nil。
// 否则向反序列化得到的 nil 切片 append 会分配新底层数组，
// 而 JSON 持久化仍经由原切片头，导致追加的主题/版本丢失。
func normalizeSlices(db *domain.DB) {
	for i := range db.Notes {
		if db.Notes[i].Tags == nil {
			db.Notes[i].Tags = []string{}
		}
		if db.Notes[i].Points == nil {
			db.Notes[i].Points = []domain.Point{}
		}
	}
	for i := range db.Merges {
		normalizeMerge(&db.Merges[i])
	}
}

func normalizeMerge(merge *domain.Merge) {
	if merge.SourceNoteIDs == nil {
		merge.SourceNoteIDs = []string{}
	}
	if merge.Themes == nil {
		merge.Themes = []domain.Theme{}
	}
	if merge.Versions == nil {
		merge.Versions = []domain.MergeVersion{}
	}
	for i := range merge.Themes {
		if merge.Themes[i].Keywords == nil {
			merge.Themes[i].Keywords = []string{}
		}
		if merge.Themes[i].Paragraphs == nil {
			merge.Themes[i].Paragraphs = []domain.Paragraph{}
		}
		for j := range merge.Themes[i].Paragraphs {
			if merge.Themes[i].Paragraphs[j].Sources == nil {
				merge.Themes[i].Paragraphs[j].Sources = []domain.SourcePoint{}
			}
		}
	}
	for i := range merge.Versions {
		if merge.Versions[i].Themes == nil {
			merge.Versions[i].Themes = []domain.Theme{}
		}
	}
}

// persistLocked 先写临时文件再原子替换，避免写坏 JSON。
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

func (s *Store) newID(prefix string) string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "_" + hex.EncodeToString(b)
}
