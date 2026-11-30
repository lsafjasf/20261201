package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"churnlens/internal/domain"
)

var (
	ErrNotFound = errors.New("用户不存在")
	ErrNoChange = errors.New("归因结论未发生变化")
)

type userFile struct {
	Users []domain.User `json:"users"`
}

type versionFile struct {
	FormatVersion   int                     `json:"formatVersion"`
	Classifications []domain.Classification `json:"classifications"`
}

type Store struct {
	mu        sync.RWMutex
	dir       string
	users     []domain.User
	versions  []domain.Classification
	now       func() time.Time
	usersByID map[string]domain.User
}

func New(dir string) (*Store, error) {
	store := &Store{dir: dir, now: time.Now}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *Store) load() error {
	usersPath := filepath.Join(s.dir, "users.json")
	rawUsers, err := os.ReadFile(usersPath)
	if err != nil {
		return fmt.Errorf("读取用户数据: %w", err)
	}
	var users userFile
	if err := json.Unmarshal(rawUsers, &users); err != nil {
		return fmt.Errorf("解析用户数据: %w", err)
	}
	s.users = users.Users
	s.usersByID = make(map[string]domain.User, len(s.users))
	for _, user := range s.users {
		s.usersByID[user.ID] = user
	}

	versionsPath := filepath.Join(s.dir, "classifications.json")
	rawVersions, err := os.ReadFile(versionsPath)
	if errors.Is(err, os.ErrNotExist) {
		s.versions = nil
		return s.ensureSeedVersions()
	}
	if err != nil {
		return fmt.Errorf("读取归因版本: %w", err)
	}
	var versions versionFile
	if err := json.Unmarshal(rawVersions, &versions); err != nil {
		return fmt.Errorf("解析归因版本: %w", err)
	}
	s.versions = versions.Classifications
	return nil
}

func (s *Store) Users() []domain.User {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.User(nil), s.users...)
}

func (s *Store) User(id string) (domain.User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	user, ok := s.usersByID[id]
	return user, ok
}

func (s *Store) Latest(userID string) (domain.Classification, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.latestLocked(userID)
}

func (s *Store) History(userID string) []domain.Classification {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]domain.Classification, 0)
	for _, version := range s.versions {
		if version.UserID == userID {
			result = append(result, version)
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		return result[i].Version > result[j].Version
	})
	return result
}

func (s *Store) Version(userID, versionID string) (domain.Classification, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, version := range s.versions {
		if version.UserID == userID && version.ID == versionID {
			return version, true
		}
	}
	return domain.Classification{}, false
}

func (s *Store) latestLocked(userID string) (domain.Classification, bool) {
	var latest domain.Classification
	found := false
	for _, version := range s.versions {
		if version.UserID != userID {
			continue
		}
		if !found || version.Version > latest.Version {
			latest = version
			found = true
		}
	}
	return latest, found
}

func (s *Store) persistLocked() error {
	payload := versionFile{FormatVersion: 1, Classifications: s.versions}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("编码归因版本: %w", err)
	}
	data = append(data, '\n')
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("创建数据目录: %w", err)
	}
	tmp, err := os.CreateTemp(s.dir, ".classifications-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时文件: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("写入临时文件: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("同步临时文件: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭临时文件: %w", err)
	}
	target := filepath.Join(s.dir, "classifications.json")
	if err := os.Rename(tmpName, target); err != nil {
		return fmt.Errorf("替换归因版本文件: %w", err)
	}
	return nil
}
