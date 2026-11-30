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

var (
	errMapNotFound   = errors.New("map not found")
	errTopicNotFound = errors.New("topic not found")
	errLinkNotFound  = errors.New("article association not found")
)

type MapStore struct {
	mu    sync.RWMutex
	maps  []TopicMap
	path  string
	cache map[string]Article
}

func NewMapStore(path string, articles []Article) (*MapStore, error) {
	store := &MapStore{
		path:  path,
		maps:  make([]TopicMap, 0),
		cache: make(map[string]Article, len(articles)),
	}
	for _, article := range articles {
		store.cache[article.ID] = article
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *MapStore) load() error {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read map store: %w", err)
	}
	if len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, &s.maps); err != nil {
		return fmt.Errorf("decode map store: %w", err)
	}
	return nil
}

func (s *MapStore) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	data, err := json.MarshalIndent(s.maps, "", "  ")
	if err != nil {
		return fmt.Errorf("encode map store: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write map store: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("replace map store: %w", err)
	}
	return nil
}

func (s *MapStore) List() []TopicMap {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]TopicMap, len(s.maps))
	copy(result, s.maps)
	sort.Slice(result, func(i, j int) bool {
		return result[i].UpdatedAt.After(result[j].UpdatedAt)
	})
	return result
}

func (s *MapStore) Get(id string) (TopicMap, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, topicMap := range s.maps {
		if topicMap.ID == id {
			return topicMap, nil
		}
	}
	return TopicMap{}, errMapNotFound
}

func (s *MapStore) Add(topicMap TopicMap) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	topicMap.UpdatedAt = time.Now().UTC()
	s.maps = append(s.maps, topicMap)
	return s.saveLocked()
}

func (s *MapStore) CreateFromArticles(articles []Article, title string) (TopicMap, error) {
	if len(articles) == 0 {
		return TopicMap{}, errors.New("at least one article is required")
	}
	topicMap := GenerateMap(articles, title)
	if err := s.Add(topicMap); err != nil {
		return TopicMap{}, err
	}
	return topicMap, nil
}

func (s *MapStore) UpdateLayout(id string, update LayoutUpdate) (TopicMap, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.findLocked(id)
	if index < 0 {
		return TopicMap{}, errMapNotFound
	}
	topicMap := s.maps[index]
	for _, position := range update.Topics {
		for topicIndex := range topicMap.Topics {
			if topicMap.Topics[topicIndex].ID == position.ID {
				topicMap.Topics[topicIndex].Position = Point{
					X: clamp(position.X, 0, 1200),
					Y: clamp(position.Y, 0, 900),
				}
			}
		}
	}
	if topicMap.ArticlePositions == nil {
		topicMap.ArticlePositions = make(map[string]Point)
	}
	for _, position := range update.Articles {
		topicMap.ArticlePositions[position.ID] = Point{
			X: clamp(position.X, 0, 1200),
			Y: clamp(position.Y, 0, 900),
		}
	}
	topicMap.UpdatedAt = time.Now().UTC()
	s.maps[index] = topicMap
	if err := s.saveLocked(); err != nil {
		return TopicMap{}, err
	}
	return topicMap, nil
}

func (s *MapStore) MergeTopics(id, sourceID, targetID string) (TopicMap, error) {
	if sourceID == targetID {
		return TopicMap{}, errors.New("cannot merge a topic into itself")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.findLocked(id)
	if index < 0 {
		return TopicMap{}, errMapNotFound
	}
	topicMap := s.maps[index]
	sourceIndex, targetIndex := -1, -1
	for topicIndex := range topicMap.Topics {
		switch topicMap.Topics[topicIndex].ID {
		case sourceID:
			sourceIndex = topicIndex
		case targetID:
			targetIndex = topicIndex
		}
	}
	if sourceIndex < 0 || targetIndex < 0 {
		return TopicMap{}, errTopicNotFound
	}
	source := topicMap.Topics[sourceIndex]
	target := &topicMap.Topics[targetIndex]
	existing := make(map[string]int, len(target.Links))
	for linkIndex, link := range target.Links {
		existing[link.ArticleID] = linkIndex
	}
	for _, link := range source.Links {
		if linkIndex, ok := existing[link.ArticleID]; ok {
			if link.Confidence > target.Links[linkIndex].Confidence {
				target.Links[linkIndex] = link
			}
			continue
		}
		target.Links = append(target.Links, link)
		existing[link.ArticleID] = len(target.Links) - 1
	}
	topicMap.Topics = append(topicMap.Topics[:sourceIndex], topicMap.Topics[sourceIndex+1:]...)
	topicMap.UpdatedAt = time.Now().UTC()
	s.maps[index] = topicMap
	if err := s.saveLocked(); err != nil {
		return TopicMap{}, err
	}
	return topicMap, nil
}

func (s *MapStore) DeleteLink(mapID, topicID, articleID string) (TopicMap, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.findLocked(mapID)
	if index < 0 {
		return TopicMap{}, errMapNotFound
	}
	topicMap := s.maps[index]
	for topicIndex := range topicMap.Topics {
		if topicMap.Topics[topicIndex].ID != topicID {
			continue
		}
		for linkIndex, link := range topicMap.Topics[topicIndex].Links {
			if link.ArticleID == articleID {
				topicMap.Topics[topicIndex].Links = append(
					topicMap.Topics[topicIndex].Links[:linkIndex],
					topicMap.Topics[topicIndex].Links[linkIndex+1:]...,
				)
				topicMap.UpdatedAt = time.Now().UTC()
				s.maps[index] = topicMap
				if err := s.saveLocked(); err != nil {
					return TopicMap{}, err
				}
				return topicMap, nil
			}
		}
		return TopicMap{}, errLinkNotFound
	}
	return TopicMap{}, errTopicNotFound
}

func (s *MapStore) Article(id string) (Article, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	article, ok := s.cache[id]
	return article, ok
}

func (s *MapStore) findLocked(id string) int {
	for index := range s.maps {
		if s.maps[index].ID == id {
			return index
		}
	}
	return -1
}

func clamp(value, min, max float64) float64 {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}
