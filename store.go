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
	mu    sync.Mutex
	path  string
	model *MockModel
	data  StoreData
}

type EvidenceInput struct {
	Tenant     string    `json:"tenant"`
	Department string    `json:"department"`
	Channel    string    `json:"channel"`
	Session    string    `json:"session"`
	Question   string    `json:"question"`
	AskedAt    time.Time `json:"asked_at"`
	Actor      string    `json:"actor"`
}

type IngestResult struct {
	Evidence   Evidence       `json:"evidence"`
	Topic      Topic          `json:"topic"`
	Created    bool           `json:"created"`
	Reopened   bool           `json:"reopened"`
	Classified Classification `json:"classified"`
}

func OpenStore(path string, model *MockModel) (*Store, error) {
	s := &Store{path: path, model: model}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.data = seedData(model, time.Now())
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
		if err := s.seedHistoryIfEmpty(); err != nil {
			return nil, err
		}
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &s.data); err != nil {
		return nil, fmt.Errorf("decode store: %w", err)
	}
	if s.data.Version == 0 {
		s.data.Version = 1
	}
	if err := s.seedHistoryIfEmpty(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked()
}

func (s *Store) saveLocked() error {
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) Stats() (topics, evidence, snapshots int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.data.Topics), len(s.data.Evidence), len(s.data.Snapshots)
}

func (s *Store) Ingest(input EvidenceInput, now time.Time) (IngestResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	input.Question = strings.TrimSpace(input.Question)
	if input.Question == "" {
		return IngestResult{}, errors.New("问题内容不能为空")
	}
	input.Tenant = fallback(input.Tenant, tenantDefs[0])
	input.Department = fallback(input.Department, departmentDefs[0])
	input.Channel = fallback(input.Channel, channelDefs[0])
	input.Session = fallback(input.Session, newID("SES"))
	input.Actor = fallback(input.Actor, "当前用户")
	if input.AskedAt.IsZero() {
		input.AskedAt = now
	}

	classification := s.model.Classify(input.Question)
	evidenceID := newID("EVI")
	index := s.matchTopicLocked(classification, input.Question)
	created := index < 0
	reopened := false
	var topic Topic
	if created {
		topic = Topic{
			ID:                     newID("GAP"),
			Signature:              classification.Signature,
			CanonicalIntent:        classification.Intent,
			RepresentativeQuestion: cleanDisplayQuestion(input.Question),
			Status:                 statusOpen,
			CreatedAt:              input.AskedAt,
			UpdatedAt:              now,
		}
		s.data.Topics = append(s.data.Topics, topic)
		index = len(s.data.Topics) - 1
	} else {
		topic = s.data.Topics[index]
		if topic.Status == statusIgnored {
			topic.Status = statusOpen
			topic.ReopenedAt = timePtr(now)
			topic.ReopenCount++
			reopened = true
			s.data.Events = append(s.data.Events, TopicEvent{
				ID: newID("EVT"), TopicID: topic.ID, Type: "reopened",
				Actor: "自动规则 · 新证据", Detail: "已忽略主题收到新证据，自动恢复跟踪",
				EvidenceID: evidenceID, At: now,
			})
		}
	}

	evidence := Evidence{
		ID:         evidenceID,
		TopicID:    topic.ID,
		Tenant:     input.Tenant,
		Department: input.Department,
		Channel:    input.Channel,
		Session:    input.Session,
		Question:   cleanDisplayQuestion(input.Question),
		AskedAt:    input.AskedAt,
		IngestedAt: now,
	}
	s.data.Evidence = append(s.data.Evidence, evidence)
	topic.UpdatedAt = now
	topic.RepresentativeQuestion = chooseRepresentative(s.data.Evidence, topic.ID)
	s.data.Topics[index] = topic
	s.data.Events = append(s.data.Events, TopicEvent{
		ID: newID("EVT"), TopicID: topic.ID, Type: "evidence",
		Actor: input.Actor, Detail: "收录新证据：" + snippet(evidence.Question, 34),
		EvidenceID: evidence.ID, At: now,
	})
	if created {
		s.data.Events = append(s.data.Events, TopicEvent{
			ID: newID("EVT"), TopicID: topic.ID, Type: "created",
			Actor: "本地 Mock 模型", Detail: "识别为新知识缺口 · " + topic.CanonicalIntent,
			At: now,
		})
	}

	if err := s.saveLocked(); err != nil {
		return IngestResult{}, err
	}
	return IngestResult{
		Evidence: evidence, Topic: topic, Created: created,
		Reopened: reopened, Classified: classification,
	}, nil
}

func (s *Store) matchTopicLocked(c Classification, question string) int {
	best, bestScore := -1, 0.0
	for i, topic := range s.data.Topics {
		if topic.Signature == c.Signature && c.Signature != "" {
			return i
		}
		score := s.model.Similarity(topic.RepresentativeQuestion, question)
		if score > bestScore {
			best, bestScore = i, score
		}
	}
	if bestScore >= s.model.Threshold {
		return best
	}
	return -1
}

func (s *Store) IgnoreTopic(topicID, actor, reason string, now time.Time) (Topic, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.topicIndexLocked(topicID)
	if index < 0 {
		return Topic{}, errors.New("主题不存在")
	}
	topic := s.data.Topics[index]
	if topic.Status == statusIgnored {
		return topic, nil
	}
	actor = fallback(actor, "当前用户")
	reason = fallback(reason, "用户选择忽略")
	topic.Status = statusIgnored
	topic.IgnoredAt = timePtr(now)
	topic.IgnoredBy = actor
	topic.IgnoreReason = reason
	topic.UpdatedAt = now
	s.data.Topics[index] = topic
	s.data.Events = append(s.data.Events, TopicEvent{
		ID: newID("EVT"), TopicID: topic.ID, Type: "ignored",
		Actor: actor, Detail: "忽略主题：" + reason, At: now,
	})
	if err := s.saveLocked(); err != nil {
		return Topic{}, err
	}
	return topic, nil
}

func (s *Store) ReopenTopic(topicID, actor string, now time.Time) (Topic, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.topicIndexLocked(topicID)
	if index < 0 {
		return Topic{}, errors.New("主题不存在")
	}
	topic := s.data.Topics[index]
	if topic.Status == statusOpen {
		return topic, nil
	}
	actor = fallback(actor, "当前用户")
	topic.Status = statusOpen
	topic.ReopenedAt = timePtr(now)
	topic.ReopenCount++
	topic.UpdatedAt = now
	s.data.Topics[index] = topic
	s.data.Events = append(s.data.Events, TopicEvent{
		ID: newID("EVT"), TopicID: topic.ID, Type: "reopened",
		Actor: actor, Detail: "手动恢复跟踪", At: now,
	})
	if err := s.saveLocked(); err != nil {
		return Topic{}, err
	}
	return topic, nil
}

func (s *Store) topicIndexLocked(topicID string) int {
	for i, topic := range s.data.Topics {
		if topic.ID == topicID {
			return i
		}
	}
	return -1
}

func (s *Store) topicByIDLocked(topicID string) (Topic, bool) {
	index := s.topicIndexLocked(topicID)
	if index < 0 {
		return Topic{}, false
	}
	return s.data.Topics[index], true
}

func chooseRepresentative(all []Evidence, topicID string) string {
	candidates := make([]Evidence, 0)
	for _, evidence := range all {
		if evidence.TopicID == topicID {
			candidates = append(candidates, evidence)
		}
	}
	if len(candidates) == 0 {
		return ""
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		pi := representativePriority(candidates[i].Question)
		pj := representativePriority(candidates[j].Question)
		if pi != pj {
			return pi < pj
		}
		ci := len([]rune(candidates[i].Question))
		cj := len([]rune(candidates[j].Question))
		if ci == cj {
			return candidates[i].AskedAt.Before(candidates[j].AskedAt)
		}
		return ci < cj
	})
	return cleanDisplayQuestion(candidates[0].Question)
}

func representativePriority(question string) int {
	switch {
	case strings.Contains(question, "如何"):
		return 0
	case strings.Contains(question, "怎么办"), strings.Contains(question, "多久"),
		strings.Contains(question, "什么时候"):
		return 1
	case strings.HasPrefix(question, "优惠券"), strings.HasPrefix(question, "看板"):
		return 2
	case strings.Contains(question, "怎么"):
		return 3
	default:
		return 4
	}
}

func fallback(value, fallbackValue string) string {
	if strings.TrimSpace(value) == "" {
		return fallbackValue
	}
	return strings.TrimSpace(value)
}

func newID(prefix string) string {
	buf := make([]byte, 5)
	_, _ = rand.Read(buf)
	return prefix + "-" + hex.EncodeToString(buf)
}

func timePtr(t time.Time) *time.Time {
	return &t
}

func snippet(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}

func roleByKey(key string) RoleDef {
	for _, role := range roleDefs {
		if role.Key == key {
			return role
		}
	}
	return roleDefs[0]
}

func periodByKey(key string) PeriodDef {
	for _, period := range periodDefs {
		if period.Key == key {
			return period
		}
	}
	return periodDefs[0]
}
