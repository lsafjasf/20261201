package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

var (
	errArticleNotFound = errors.New("article not found")
	errInvalidDraft    = errors.New("invalid draft")
)

type Store struct {
	mu       sync.RWMutex
	path     string
	articles []*Article
}

func OpenStore(path string) (*Store, error) {
	store := &Store{path: path}
	payload, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		store.articles = seedArticles()
		store.mu.Lock()
		err = store.persistLocked()
		store.mu.Unlock()
		return store, err
	}
	if err != nil {
		return nil, fmt.Errorf("read store: %w", err)
	}

	var saved articleStore
	if err := json.Unmarshal(payload, &saved); err != nil {
		return nil, fmt.Errorf("decode store: %w", err)
	}
	store.articles = saved.Articles
	if len(store.articles) == 0 {
		store.articles = seedArticles()
		store.mu.Lock()
		err = store.persistLocked()
		store.mu.Unlock()
		return store, err
	}
	return store, nil
}

func (s *Store) List() []ArticleSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()

	summaries := make([]ArticleSummary, 0, len(s.articles))
	for _, article := range s.articles {
		summaries = append(summaries, ArticleSummary{
			ID:            article.ID,
			Title:         article.Draft.Title,
			UpdatedAt:     article.UpdatedAt,
			VersionCount:  len(article.Versions),
			NodeCount:     countNodes(article.Draft.Outline),
			SourcePreview: truncateRunes(cleanSentence(article.Source), 46),
			Dirty:         article.Dirty,
		})
	}
	sort.Slice(summaries, func(i, j int) bool {
		return summaries[i].UpdatedAt.After(summaries[j].UpdatedAt)
	})
	return summaries
}

func (s *Store) Get(id string) (*Article, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, article := range s.articles {
		if article.ID == id {
			return cloneArticle(article), nil
		}
	}
	return nil, errArticleNotFound
}

func (s *Store) Create(title, source string) (*Article, error) {
	source = strings.TrimSpace(source)
	if utf8.RuneCountInString(source) < 20 {
		return nil, fmt.Errorf("%w: 原文至少需要 20 个字符", errInvalidDraft)
	}
	if utf8.RuneCountInString(source) > maxSourceLength {
		return nil, fmt.Errorf("%w: 原文不能超过 120000 个字符", errInvalidDraft)
	}

	now := time.Now().UTC()
	draft := generateMockDraft(source, title)
	if err := validateDraft(draft.Title, draft.Outline); err != nil {
		return nil, err
	}

	article := &Article{
		ID:        newID("art"),
		Source:    source,
		CreatedAt: now,
		UpdatedAt: now,
		Draft:     draft,
	}
	article.Versions = []Version{versionFromDraft(article, draft, "模型初稿")}
	article.LastSavedAt = now
	appendHistory(article, "generate", "生成提纲", fmt.Sprintf("模型生成 3 级提纲，共 %d 个节点", countNodes(draft.Outline)), 1)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.articles = append([]*Article{article}, s.articles...)
	if err := s.persistLocked(); err != nil {
		s.articles = s.articles[1:]
		return nil, err
	}
	return cloneArticle(article), nil
}

func (s *Store) UpdateDraft(id, title string, outline []Node, action, detail string) (*Article, error) {
	if err := validateDraft(title, outline); err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	article, err := s.findLocked(id)
	if err != nil {
		return nil, err
	}
	changed := article.Draft.Title != strings.TrimSpace(title) || !reflect.DeepEqual(article.Draft.Outline, outline)
	article.Draft.Title = strings.TrimSpace(title)
	article.Draft.Outline = cloneNodes(outline)
	article.Draft.UpdatedAt = time.Now().UTC()
	article.UpdatedAt = article.Draft.UpdatedAt
	article.Dirty = changed

	if changed && action != "" && action != "sync" {
		label := historyLabel(action)
		appendHistory(article, action, label, truncateRunes(strings.TrimSpace(detail), 180), 0)
	}
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return cloneArticle(article), nil
}

func (s *Store) SaveVersion(id, title, note string, outline []Node) (*Article, error) {
	if err := validateDraft(title, outline); err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	article, err := s.findLocked(id)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	article.Draft.Title = strings.TrimSpace(title)
	article.Draft.Outline = cloneNodes(outline)
	article.Draft.UpdatedAt = now
	article.UpdatedAt = now
	article.LastSavedAt = now
	article.Dirty = false
	if strings.TrimSpace(note) == "" {
		note = "编辑后保存"
	}
	version := versionFromDraft(article, article.Draft, truncateRunes(strings.TrimSpace(note), 60))
	article.Versions = append(article.Versions, version)
	appendHistory(article, "save", "保存版本", fmt.Sprintf("保存为文章版本 v%d", version.Number), version.Number)

	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return cloneArticle(article), nil
}

func (s *Store) findLocked(id string) (*Article, error) {
	for _, article := range s.articles {
		if article.ID == id {
			return article, nil
		}
	}
	return nil, errArticleNotFound
}

func (s *Store) persistLocked() error {
	payload, err := json.MarshalIndent(articleStore{Articles: s.articles}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode store: %w", err)
	}
	payload = append(payload, '\n')
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	tempPath := s.path + ".tmp"
	if err := os.WriteFile(tempPath, payload, 0o644); err != nil {
		return fmt.Errorf("write store: %w", err)
	}
	if err := os.Rename(tempPath, s.path); err != nil {
		return fmt.Errorf("replace store: %w", err)
	}
	return nil
}

func validateDraft(title string, outline []Node) error {
	if n := utf8.RuneCountInString(strings.TrimSpace(title)); n == 0 || n > 80 {
		return fmt.Errorf("%w: 标题需为 1 到 80 个字符", errInvalidDraft)
	}
	if len(outline) == 0 {
		return fmt.Errorf("%w: 提纲不能为空", errInvalidDraft)
	}
	seen := make(map[string]bool)
	total := 0
	var walk func(nodes []Node, depth int) error
	walk = func(nodes []Node, depth int) error {
		if depth > maxNodeDepth {
			return fmt.Errorf("%w: 最多支持三级提纲", errInvalidDraft)
		}
		for _, node := range nodes {
			total++
			if total > maxNodes {
				return fmt.Errorf("%w: 提纲节点不能超过 %d 个", errInvalidDraft, maxNodes)
			}
			if node.ID == "" || seen[node.ID] {
				return fmt.Errorf("%w: 节点标识缺失或重复", errInvalidDraft)
			}
			seen[node.ID] = true
			if n := utf8.RuneCountInString(strings.TrimSpace(node.Title)); n == 0 || n > 120 {
				return fmt.Errorf("%w: 节点标题需为 1 到 120 个字符", errInvalidDraft)
			}
			if n := utf8.RuneCountInString(strings.TrimSpace(node.CorePoint)); n == 0 || n > 600 {
				return fmt.Errorf("%w: 核心观点需为 1 到 600 个字符", errInvalidDraft)
			}
			if len(node.Children) > 0 {
				if err := walk(node.Children, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(outline, 1)
}

func historyLabel(action string) string {
	switch action {
	case "title":
		return "修改标题"
	case "reorder":
		return "调整顺序"
	case "delete":
		return "删除节点"
	case "restore":
		return "恢复草稿"
	default:
		return "更新提纲"
	}
}

func appendHistory(article *Article, action, label, detail string, version int) {
	article.History = append([]HistoryEntry{{
		ID:      newID("h"),
		Action:  action,
		Label:   label,
		Detail:  detail,
		At:      time.Now().UTC(),
		Version: version,
	}}, article.History...)
	if len(article.History) > 80 {
		article.History = article.History[:80]
	}
}

func versionFromDraft(article *Article, draft Draft, note string) Version {
	return Version{
		Number:    len(article.Versions) + 1,
		Title:     draft.Title,
		Thesis:    draft.Thesis,
		Outline:   cloneNodes(draft.Outline),
		CreatedAt: time.Now().UTC(),
		Note:      note,
	}
}

func countNodes(nodes []Node) int {
	total := 0
	for _, node := range nodes {
		total += 1 + countNodes(node.Children)
	}
	return total
}

func cloneArticle(article *Article) *Article {
	cloned := *article
	cloned.Draft.Outline = cloneNodes(article.Draft.Outline)
	cloned.Versions = make([]Version, len(article.Versions))
	for index, version := range article.Versions {
		cloned.Versions[index] = version
		cloned.Versions[index].Outline = cloneNodes(version.Outline)
	}
	cloned.History = append([]HistoryEntry(nil), article.History...)
	return &cloned
}

func cloneNodes(nodes []Node) []Node {
	if nodes == nil {
		return nil
	}
	cloned := make([]Node, len(nodes))
	for index, node := range nodes {
		cloned[index] = node
		cloned[index].Children = cloneNodes(node.Children)
	}
	return cloned
}
