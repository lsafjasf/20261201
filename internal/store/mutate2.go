package store

import (
	"errors"
	"time"

	"notemerger/internal/domain"
)

// MoveParagraph 把段落换到另一个已有主题，或换到用户新建的主题。
func (s *Store) MoveParagraph(mergeID, themeID, paragraphID, targetThemeID, newThemeName string) (domain.Merge, error) {
	return s.mutateMerge(mergeID, func(m *domain.Merge) error {
		fromIdx := themeIndex(m, themeID)
		if fromIdx < 0 {
			return ErrNotFound
		}
		pIdx := -1
		for i, p := range m.Themes[fromIdx].Paragraphs {
			if p.ID == paragraphID {
				pIdx = i
				break
			}
		}
		if pIdx < 0 {
			return ErrNotFound
		}

		// 先把段落取出并从源主题删除，避免后续 append 扩容让指针失效。
		para := m.Themes[fromIdx].Paragraphs[pIdx]
		m.Themes[fromIdx].Paragraphs = append(
			m.Themes[fromIdx].Paragraphs[:pIdx],
			m.Themes[fromIdx].Paragraphs[pIdx+1:]...)

		targetIdx, err := s.resolveTargetIndex(m, targetThemeID, newThemeName)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		para.UpdatedAt = now
		m.Themes[targetIdx].Paragraphs = append(m.Themes[targetIdx].Paragraphs, para)
		m.Themes[targetIdx].UpdatedAt = now
		m.Themes[fromIdx].UpdatedAt = now
		return nil
	})
}

func themeIndex(m *domain.Merge, themeID string) int {
	for i := range m.Themes {
		if m.Themes[i].ID == themeID {
			return i
		}
	}
	return -1
}

func (s *Store) resolveTargetIndex(m *domain.Merge, targetThemeID, newThemeName string) (int, error) {
	if newThemeName != "" {
		now := time.Now().UTC()
		theme := domain.Theme{
			ID:         s.newID("theme"),
			Name:       newThemeName,
			Keywords:   []string{},
			Paragraphs: []domain.Paragraph{},
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		m.Themes = append(m.Themes, theme)
		return len(m.Themes) - 1, nil
	}
	if targetThemeID == "" {
		return -1, errors.New("目标主题不存在")
	}
	idx := themeIndex(m, targetThemeID)
	if idx < 0 {
		return -1, errors.New("目标主题不存在")
	}
	return idx, nil
}

// RenameTheme 修改主题名称。
func (s *Store) RenameTheme(mergeID, themeID, name string) (domain.Merge, error) {
	return s.mutateMerge(mergeID, func(m *domain.Merge) error {
		theme := findTheme(m, themeID)
		if theme == nil {
			return ErrNotFound
		}
		theme.Name = name
		theme.UpdatedAt = time.Now().UTC()
		return nil
	})
}

// SaveVersion 把当前工作稿固化为一个新版本快照，旧版本全部保留。
func (s *Store) SaveVersion(mergeID, label string) (domain.Merge, error) {
	return s.mutateMerge(mergeID, func(m *domain.Merge) error {
		next := m.CurrentVersion + 1
		if label == "" {
			label = "v" + itoa(next) + " 手动保存"
		}
		m.Versions = append(m.Versions, domain.MergeVersion{
			Version:   next,
			Label:     label,
			Summary:   summarize(m.Themes),
			Themes:    deepCopy(m.Themes),
			CreatedAt: time.Now().UTC(),
		})
		m.CurrentVersion = next
		return nil
	})
}

// Finalize 定稿：先存一个新版本快照，再把状态切为 finalized。
func (s *Store) Finalize(mergeID string) (domain.Merge, error) {
	return s.mutateMerge(mergeID, func(m *domain.Merge) error {
		next := m.CurrentVersion + 1
		m.Versions = append(m.Versions, domain.MergeVersion{
			Version:   next,
			Label:     "定稿版本",
			Summary:   summarize(m.Themes),
			Themes:    deepCopy(m.Themes),
			CreatedAt: time.Now().UTC(),
		})
		m.CurrentVersion = next
		m.Status = domain.StatusFinalized
		return nil
	})
}

// Reopen 把定稿的合并稿重新切回草稿，便于继续修订。
func (s *Store) Reopen(mergeID string) (domain.Merge, error) {
	return s.mutateMerge(mergeID, func(m *domain.Merge) error {
		m.Status = domain.StatusDraft
		return nil
	})
}

func themeCountText(n int) string {
	return itoa(n) + " 个主题"
}

func paragraphCountText(n int) string {
	return itoa(n) + " 个有效段落"
}
