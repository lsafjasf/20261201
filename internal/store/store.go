// Package store 负责工作台状态的 JSON 文件持久化与业务操作。
package store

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

	"feedbackbench/internal/mockmodel"
	"feedbackbench/internal/model"
)

var (
	ErrNotFound     = errors.New("cluster not found")
	ErrEmptyContent = errors.New("feedback content is empty")
)

// Store 用互斥锁保护内存状态，并在每次变更后写回 JSON 文件。
type Store struct {
	mu        sync.Mutex
	path      string
	workspace *model.Workspace
}

// New 打开或初始化存储。dataDir 不存在时会自动创建。
func New(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	path := filepath.Join(dataDir, "workspace.json")
	ws := &model.Workspace{
		Version:  1,
		Feedback: map[string]*model.Feedback{},
		Clusters: map[string]*model.Cluster{},
	}
	if data, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, ws); err != nil {
			return nil, fmt.Errorf("parse workspace: %w", err)
		}
		if ws.Feedback == nil {
			ws.Feedback = map[string]*model.Feedback{}
		}
		if ws.Clusters == nil {
			ws.Clusters = map[string]*model.Cluster{}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read workspace: %w", err)
	}
	return &Store{path: path, workspace: ws}, nil
}

// Import 对反馈逐条做 mock 聚类与情绪分析，然后写入对应主题。
// 同一主题在工作台中只保留一个分组（按 topicKey 复用）。
func (s *Store) Import(raws []model.RawFeedback) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	count := 0
	now := time.Now().UTC().Format(time.RFC3339)
	for _, raw := range raws {
		content := normalize(raw.Content)
		if content == "" {
			return count, ErrEmptyContent
		}
		topicKey := mockmodel.ClassifyTopic(content)
		cluster := s.findClusterByTopic(topicKey)
		if cluster == nil {
			cluster = &model.Cluster{
				ID:          newID("cl"),
				TopicKey:    topicKey,
				Name:        mockmodel.TopicName(topicKey),
				FeedbackIDs: []string{},
				CreatedAt:   now,
			}
			s.workspace.Clusters[cluster.ID] = cluster
		}
		fb := &model.Feedback{
			ID:        newID("fb"),
			Content:   content,
			Source:    normalize(raw.Source),
			Sentiment: mockmodel.AnalyzeSentiment(content),
			ClusterID: cluster.ID,
			CreatedAt: now,
		}
		s.workspace.Feedback[fb.ID] = fb
		cluster.FeedbackIDs = append(cluster.FeedbackIDs, fb.ID)
		cluster.UpdatedAt = now
		count++
	}
	s.workspace.UpdatedAt = now
	if err := s.persistLocked(); err != nil {
		return count, err
	}
	return count, nil
}

// Rename 修改主题展示名。
func (s *Store) Rename(clusterID, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cluster, ok := s.workspace.Clusters[clusterID]
	if !ok {
		return ErrNotFound
	}
	name = normalize(name)
	if name == "" {
		return errors.New("cluster name is empty")
	}
	cluster.Name = name
	cluster.UpdatedAt = touch(s.workspace)
	return s.persistLocked()
}

// Ignore 标记或取消标记主题为忽略。
func (s *Store) Ignore(clusterID string, ignored bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cluster, ok := s.workspace.Clusters[clusterID]
	if !ok {
		return ErrNotFound
	}
	cluster.Ignored = ignored
	cluster.UpdatedAt = touch(s.workspace)
	return s.persistLocked()
}

// Merge 把 source 主题合并进 target：反馈迁移后删除 source 分组。
func (s *Store) Merge(targetID, sourceID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if targetID == sourceID {
		return errors.New("cannot merge cluster into itself")
	}
	target, ok := s.workspace.Clusters[targetID]
	if !ok {
		return ErrNotFound
	}
	source, ok := s.workspace.Clusters[sourceID]
	if !ok {
		return ErrNotFound
	}
	now := time.Now().UTC().Format(time.RFC3339)
	for _, fbID := range source.FeedbackIDs {
		if fb, ok := s.workspace.Feedback[fbID]; ok {
			fb.ClusterID = target.ID
		}
		target.FeedbackIDs = append(target.FeedbackIDs, fbID)
	}
	delete(s.workspace.Clusters, source.ID)
	target.UpdatedAt = now
	s.workspace.UpdatedAt = now
	return s.persistLocked()
}

// Reset 清空全部反馈与主题。
func (s *Store) Reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.workspace.Feedback = map[string]*model.Feedback{}
	s.workspace.Clusters = map[string]*model.Cluster{}
	touch(s.workspace)
	return s.persistLocked()
}

// Snapshot 构造带统计信息的只读视图。
func (s *Store) Snapshot() *model.State {
	s.mu.Lock()
	defer s.mu.Unlock()

	total := len(s.workspace.Feedback)
	views := make([]*model.ClusterView, 0, len(s.workspace.Clusters))
	ignoredCount := 0
	for _, cluster := range s.workspace.Clusters {
		view := buildView(cluster, s.workspace.Feedback, total)
		if cluster.Ignored {
			ignoredCount += view.Count
		}
		views = append(views, view)
	}
	sort.Slice(views, func(i, j int) bool {
		if views[i].Count != views[j].Count {
			return views[i].Count > views[j].Count
		}
		return views[i].ID < views[j].ID
	})

	feedbacks := make([]*model.Feedback, 0, total)
	for _, fb := range s.workspace.Feedback {
		feedbacks = append(feedbacks, fb)
	}
	sort.Slice(feedbacks, func(i, j int) bool {
		return feedbacks[i].CreatedAt > feedbacks[j].CreatedAt
	})

	return &model.State{
		Feedback:     feedbacks,
		Clusters:     views,
		Total:        total,
		IgnoredCount: ignoredCount,
		UpdatedAt:    s.workspace.UpdatedAt,
	}
}

func buildView(cluster *model.Cluster, feedbacks map[string]*model.Feedback, total int) *model.ClusterView {
	view := &model.ClusterView{
		ID:          cluster.ID,
		TopicKey:    cluster.TopicKey,
		Name:        cluster.Name,
		Ignored:     cluster.Ignored,
		FeedbackIDs: append([]string{}, cluster.FeedbackIDs...),
		Sentiment:   model.SentimentStat{Label: "neutral"},
	}
	type scored struct {
		id    string
		score float64
	}
	ranked := make([]scored, 0, len(cluster.FeedbackIDs))
	for _, fbID := range cluster.FeedbackIDs {
		fb, ok := feedbacks[fbID]
		if !ok {
			continue
		}
		view.Count++
		switch fb.Sentiment {
		case mockmodel.SentimentPositive:
			view.Sentiment.Positive++
		case mockmodel.SentimentNegative:
			view.Sentiment.Negative++
		default:
			view.Sentiment.Neutral++
		}
		ranked = append(ranked, scored{id: fbID, score: mockmodel.MockScore(fb.Content)})
	}
	if total > 0 {
		view.Percent = roundPercent(float64(view.Count) * 100 / float64(total))
	}
	view.Sentiment.Label = dominantSentiment(view.Sentiment)
	if len(ranked) > 0 {
		sort.Slice(ranked, func(i, j int) bool {
			if ranked[i].score != ranked[j].score {
				return ranked[i].score > ranked[j].score
			}
			return ranked[i].id < ranked[j].id
		})
		if fb, ok := feedbacks[ranked[0].id]; ok {
			view.Representative = fb.Content
		}
	}
	return view
}

func dominantSentiment(stat model.SentimentStat) string {
	switch {
	case stat.Negative > stat.Positive && stat.Negative > stat.Neutral:
		return mockmodel.SentimentNegative
	case stat.Positive > stat.Negative && stat.Positive > stat.Neutral:
		return mockmodel.SentimentPositive
	default:
		return mockmodel.SentimentNeutral
	}
}

func (s *Store) findClusterByTopic(topicKey string) *model.Cluster {
	for _, cluster := range s.workspace.Clusters {
		if cluster.TopicKey == topicKey {
			return cluster
		}
	}
	return nil
}

func (s *Store) persistLocked() error {
	data, err := json.MarshalIndent(s.workspace, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal workspace: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write workspace: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("replace workspace: %w", err)
	}
	return nil
}

func touch(ws *model.Workspace) string {
	now := time.Now().UTC().Format(time.RFC3339)
	ws.UpdatedAt = now
	return now
}

func normalize(value string) string {
	return strings.TrimSpace(value)
}

func roundPercent(value float64) float64 {
	return float64(int(value*10+0.5)) / 10
}

func newID(prefix string) string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "_" + hex.EncodeToString(buf)
}
