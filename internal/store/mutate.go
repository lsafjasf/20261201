package store

import (
	"errors"
	"time"

	"notemerger/internal/domain"
)

// mutateMerge 在写锁内定位合并稿，应用变更后持久化。
func (s *Store) mutateMerge(id string, fn func(*domain.Merge) error) (domain.Merge, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i := range s.db.Merges {
		if s.db.Merges[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return domain.Merge{}, ErrNotFound
	}
	if err := fn(&s.db.Merges[idx]); err != nil {
		return domain.Merge{}, err
	}
	s.db.Merges[idx].UpdatedAt = time.Now().UTC()
	if err := s.persistLocked(); err != nil {
		return domain.Merge{}, err
	}
	return deepCopy(s.db.Merges[idx]), nil
}

func findTheme(m *domain.Merge, themeID string) *domain.Theme {
	for i := range m.Themes {
		if m.Themes[i].ID == themeID {
			return &m.Themes[i]
		}
	}
	return nil
}

func findParagraph(theme *domain.Theme, paragraphID string) *domain.Paragraph {
	for i := range theme.Paragraphs {
		if theme.Paragraphs[i].ID == paragraphID {
			return &theme.Paragraphs[i]
		}
	}
	return nil
}

// SetAccepted 接受或取消接受段落。
func (s *Store) SetAccepted(mergeID, themeID, paragraphID string, accepted bool) (domain.Merge, error) {
	return s.mutateMerge(mergeID, func(m *domain.Merge) error {
		theme := findTheme(m, themeID)
		if theme == nil {
			return ErrNotFound
		}
		p := findParagraph(theme, paragraphID)
		if p == nil {
			return ErrNotFound
		}
		p.Accepted = accepted
		p.UpdatedAt = time.Now().UTC()
		theme.UpdatedAt = p.UpdatedAt
		return nil
	})
}

var ErrDeletedParagraph = errors.New("段落已删除，请先恢复再操作")

// EditParagraph 修改段落文字，但保留全部来源出处。
func (s *Store) EditParagraph(mergeID, themeID, paragraphID, text string) (domain.Merge, error) {
	return s.mutateMerge(mergeID, func(m *domain.Merge) error {
		theme := findTheme(m, themeID)
		if theme == nil {
			return ErrNotFound
		}
		p := findParagraph(theme, paragraphID)
		if p == nil {
			return ErrNotFound
		}
		if p.Deleted {
			return ErrDeletedParagraph
		}
		p.Text = text
		p.UpdatedAt = time.Now().UTC()
		theme.UpdatedAt = p.UpdatedAt
		return nil
	})
}

// SetDeleted 删除（软删除，可恢复）或恢复段落。
func (s *Store) SetDeleted(mergeID, themeID, paragraphID string, deleted bool) (domain.Merge, error) {
	return s.mutateMerge(mergeID, func(m *domain.Merge) error {
		theme := findTheme(m, themeID)
		if theme == nil {
			return ErrNotFound
		}
		p := findParagraph(theme, paragraphID)
		if p == nil {
			return ErrNotFound
		}
		p.Deleted = deleted
		if deleted {
			p.Accepted = false
		}
		p.UpdatedAt = time.Now().UTC()
		theme.UpdatedAt = p.UpdatedAt
		return nil
	})
}
