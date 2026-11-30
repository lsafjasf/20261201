package main

import (
	"crypto/rand"
	"encoding/hex"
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

type Store struct {
	mu   sync.RWMutex
	path string
	data StoreData
}

func OpenStore(path string) (*Store, error) {
	store := &Store{path: path}
	raw, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(raw, &store.data); err != nil {
			return nil, fmt.Errorf("读取数据文件失败: %w", err)
		}
		if store.data.Version == 0 {
			store.data.Version = 1
		}
		return store, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("打开数据文件失败: %w", err)
	}

	store.data = newSeedData(time.Now())
	if err := store.saveLocked(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("创建数据目录失败: %w", err)
	}
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化数据失败: %w", err)
	}
	tempPath := s.path + ".tmp"
	if err := os.WriteFile(tempPath, raw, 0o644); err != nil {
		return fmt.Errorf("写入数据文件失败: %w", err)
	}
	if err := os.Rename(tempPath, s.path); err != nil {
		return fmt.Errorf("替换数据文件失败: %w", err)
	}
	return nil
}

func newID(prefix string) string {
	var buf [6]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
	}
	return prefix + "_" + hex.EncodeToString(buf[:])
}

func (s *Store) Dashboard(from, to time.Time) DashboardResponse {
	s.mu.RLock()
	defer s.mu.RUnlock()

	complaints := s.complaintsInRangeLocked(from, to)
	topicComplaints := make(map[string][]Complaint)
	for _, complaint := range complaints {
		topicComplaints[complaint.TopicID] = append(topicComplaints[complaint.TopicID], complaint)
	}

	categoryCounts := map[string]int{}
	for _, complaint := range complaints {
		categoryCounts[complaint.Category]++
	}
	stats := DashboardStats{
		Total:      len(complaints),
		Topics:     0,
		Categories: make([]CategoryStat, 0, len(categories)),
	}
	for _, meta := range categories {
		count := categoryCounts[meta.Key]
		share := 0.0
		if stats.Total > 0 {
			share = float64(count) / float64(stats.Total)
		}
		stats.Categories = append(stats.Categories, CategoryStat{
			Key: meta.Key, Label: meta.Label, Count: count, Share: share,
		})
	}
	weekStart := time.Now().AddDate(0, 0, -7)
	for _, complaint := range complaints {
		if complaint.OccurredAt.After(weekStart) {
			stats.NewThisWeek++
		}
	}

	topics := make([]TopicView, 0)
	for _, topic := range s.data.Topics {
		items := topicComplaints[topic.ID]
		if len(items) == 0 {
			continue
		}
		view := s.topicViewLocked(topic, items, stats.Total, from, to, false)
		topics = append(topics, view)
	}
	stats.Topics = len(topics)
	categoryOrder := map[string]int{categoryProduct: 0, categoryProcess: 1, categoryEnvironment: 2}
	sort.SliceStable(topics, func(i, j int) bool {
		if categoryOrder[topics[i].Category] != categoryOrder[topics[j].Category] {
			return categoryOrder[topics[i].Category] < categoryOrder[topics[j].Category]
		}
		if topics[i].Count != topics[j].Count {
			return topics[i].Count > topics[j].Count
		}
		return topics[i].UpdatedAt.After(topics[j].UpdatedAt)
	})

	var lastImport *ImportBatch
	if len(s.data.Imports) > 0 {
		item := s.data.Imports[len(s.data.Imports)-1]
		lastImport = &item
	}
	return DashboardResponse{
		From:       from.Format("2006-01-02"),
		To:         to.Format("2006-01-02"),
		Stats:      stats,
		Topics:     topics,
		Categories: categories,
		LastImport: lastImport,
	}
}

func (s *Store) TopicDetail(id string, from, to time.Time) (TopicView, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var topic *Topic
	for i := range s.data.Topics {
		if s.data.Topics[i].ID == id {
			topic = &s.data.Topics[i]
			break
		}
	}
	if topic == nil {
		return TopicView{}, false
	}
	complaints := s.complaintsInRangeLocked(from, to)
	items := make([]Complaint, 0)
	for _, complaint := range complaints {
		if complaint.TopicID == id {
			items = append(items, complaint)
		}
	}
	total := len(complaints)
	return s.topicViewLocked(*topic, items, total, from, to, true), true
}

func (s *Store) complaintsInRangeLocked(from, to time.Time) []Complaint {
	items := make([]Complaint, 0, len(s.data.Complaints))
	for _, complaint := range s.data.Complaints {
		if complaint.OccurredAt.Before(from) || complaint.OccurredAt.After(to) {
			continue
		}
		items = append(items, complaint)
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].OccurredAt.After(items[j].OccurredAt)
	})
	return items
}

func (s *Store) topicViewLocked(topic Topic, items []Complaint, total int, from, to time.Time, detailed bool) TopicView {
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].OccurredAt.After(items[j].OccurredAt)
	})
	share := 0.0
	if total > 0 {
		share = float64(len(items)) / float64(total)
	}
	view := TopicView{
		ID:        topic.ID,
		Name:      topic.Name,
		Summary:   topic.Summary,
		Category:  topic.Category,
		Count:     len(items),
		Share:     share,
		Trend:     buildTrend(items, from, to),
		Keywords:  append([]string(nil), topic.Keywords...),
		Notes:     append([]Note(nil), topic.Notes...),
		Manual:    topic.Manual,
		UpdatedAt: topic.UpdatedAt,
	}
	view.Representative = representativeCases(items, topic.Keywords, 2)
	if detailed {
		view.Cases = make([]CaseView, 0, len(items))
		for _, item := range items {
			view.Cases = append(view.Cases, caseView(item))
		}
	}
	return view
}

func caseView(item Complaint) CaseView {
	return CaseView{
		ID:          item.ID,
		Customer:    item.Customer,
		Channel:     item.Channel,
		Content:     item.Content,
		OccurredAt:  item.OccurredAt,
		SourceLabel: item.SourceLabel,
	}
}

func representativeCases(items []Complaint, keywords []string, limit int) []CaseView {
	type scored struct {
		item  Complaint
		score int
	}
	ranked := make([]scored, 0, len(items))
	for _, item := range items {
		score := 0
		for _, keyword := range keywords {
			if strings.Contains(item.Content, keyword) {
				score += 10
			}
		}
		score += len([]rune(item.Content)) / 12
		ranked = append(ranked, scored{item: item, score: score})
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		return ranked[i].item.OccurredAt.After(ranked[j].item.OccurredAt)
	})
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}
	result := make([]CaseView, 0, len(ranked))
	for _, entry := range ranked {
		result = append(result, caseView(entry.item))
	}
	return result
}

func buildTrend(items []Complaint, from, to time.Time) []int {
	const buckets = 7
	trend := make([]int, buckets)
	span := to.Sub(from)
	if span <= 0 {
		return trend
	}
	for _, item := range items {
		index := int(float64(buckets) * item.OccurredAt.Sub(from).Hours() / span.Hours())
		if index < 0 {
			index = 0
		}
		if index >= buckets {
			index = buckets - 1
		}
		trend[index]++
	}
	return trend
}
