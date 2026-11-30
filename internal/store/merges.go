package store

import (
	"encoding/json"
	"time"

	"notemerger/internal/domain"
)

func (s *Store) ListMerges() []domain.Merge {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.Merge, len(s.db.Merges))
	copy(out, s.db.Merges)
	return out
}

func (s *Store) GetMerge(id string) (domain.Merge, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, m := range s.db.Merges {
		if m.ID == id {
			return deepCopy(m), nil
		}
	}
	return domain.Merge{}, ErrNotFound
}

// CreateMerge 持久化模型生成的合并稿，并落第一版快照。原始笔记不受影响。
func (s *Store) CreateMerge(m domain.Merge) (domain.Merge, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	m.ID = s.newID("merge")
	now := time.Now().UTC()
	m.CreatedAt = now
	m.UpdatedAt = now
	if m.Status == "" {
		m.Status = domain.StatusDraft
	}
	normalizeMerge(&m)
	m.CurrentVersion = 1
	m.Versions = []domain.MergeVersion{
		{
			Version:   1,
			Label:     "初始生成稿",
			Summary:   summarize(m.Themes),
			Themes:    deepCopy(m.Themes),
			CreatedAt: now,
		},
	}
	s.db.Merges = append(s.db.Merges, m)
	if err := s.persistLocked(); err != nil {
		return domain.Merge{}, err
	}
	return deepCopy(m), nil
}

func deepCopy[T any](v T) T {
	data, _ := json.Marshal(v)
	var out T
	_ = json.Unmarshal(data, &out)
	return out
}

func summarize(themes []domain.Theme) string {
	paragraphCount := 0
	accepted := 0
	for _, t := range themes {
		for _, p := range t.Paragraphs {
			if p.Deleted {
				continue
			}
			paragraphCount++
			if p.Accepted {
				accepted++
			}
		}
	}
	return themeCountText(len(themes)) + "，" +
		paragraphCountText(paragraphCount) + "，已接受 " + itoa(accepted) + " 段"
}
