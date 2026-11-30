package main

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

func (s *Store) ImportComplaints(records []ParsedComplaint, fileName string) (ImportResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	backup := cloneData(s.data)
	now := time.Now()
	createdTopics := map[string]bool{}
	added := 0
	for _, record := range records {
		if strings.TrimSpace(record.Content) == "" {
			continue
		}
		analysis := analyzeComplaint(record.Content)
		topic := s.findOrCreateTopicLocked(analysis, now)
		complaint := Complaint{
			ID:          newID("c"),
			Customer:    record.Customer,
			Channel:     record.Channel,
			Content:     record.Content,
			OccurredAt:  record.OccurredAt,
			ImportedAt:  now,
			Category:    analysis.Category,
			ClusterKey:  analysis.Cluster.Key,
			TopicID:     topic.ID,
			Source:      "import",
			SourceLabel: fileName,
		}
		s.data.Complaints = append(s.data.Complaints, complaint)
		for _, keyword := range analysis.Keywords {
			topic.Keywords = appendUnique(topic.Keywords, keyword)
		}
		topic.UpdatedAt = now
		createdTopics[topic.ID] = true
		added++
	}
	if added == 0 {
		return ImportResponse{}, errors.New("没有可导入的投诉")
	}
	batch := ImportBatch{
		ID:        newID("imp"),
		FileName:  strings.TrimSpace(fileName),
		Count:     added,
		CreatedAt: now,
	}
	if batch.FileName == "" {
		batch.FileName = "手动粘贴"
	}
	s.data.Imports = append(s.data.Imports, batch)
	if len(s.data.Imports) > 50 {
		s.data.Imports = s.data.Imports[len(s.data.Imports)-50:]
	}
	if err := s.saveLocked(); err != nil {
		s.data = backup
		return ImportResponse{}, err
	}
	return ImportResponse{Batch: batch, Topics: len(createdTopics), Added: added}, nil
}

func (s *Store) findOrCreateTopicLocked(analysis Analysis, now time.Time) *Topic {
	for i := range s.data.Topics {
		topic := &s.data.Topics[i]
		if topic.Category != analysis.Category {
			continue
		}
		for _, key := range topic.ClusterKeys {
			if key == analysis.Cluster.Key {
				return topic
			}
		}
	}
	topic := Topic{
		ID:          newID("t"),
		Name:        analysis.Cluster.Name,
		Summary:     analysis.Cluster.Summary,
		Category:    analysis.Category,
		ClusterKeys: []string{analysis.Cluster.Key},
		Keywords:    append([]string(nil), analysis.Keywords...),
		Notes:       []Note{},
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	s.data.Topics = append(s.data.Topics, topic)
	return &s.data.Topics[len(s.data.Topics)-1]
}

func (s *Store) UpdateTopic(id, name, category string) (TopicView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	index := -1
	for i := range s.data.Topics {
		if s.data.Topics[i].ID == id {
			index = i
			break
		}
	}
	if index < 0 {
		return TopicView{}, errors.New("主题不存在")
	}
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > 40 {
		return TopicView{}, errors.New("主题名称不能超过 40 个字")
	}
	if category != "" && !validCategory(category) {
		return TopicView{}, errors.New("无效的归因分类")
	}
	backup := cloneData(s.data)
	topic := &s.data.Topics[index]
	if name != "" {
		topic.Name = name
	}
	if category != "" {
		topic.Category = category
		for i := range s.data.Complaints {
			if s.data.Complaints[i].TopicID == id {
				s.data.Complaints[i].Category = category
			}
		}
	}
	topic.Manual = true
	topic.UpdatedAt = time.Now()
	if err := s.saveLocked(); err != nil {
		s.data = backup
		return TopicView{}, err
	}
	complaints := make([]Complaint, 0)
	for _, complaint := range s.data.Complaints {
		if complaint.TopicID == id {
			complaints = append(complaints, complaint)
		}
	}
	now := time.Now()
	view := s.topicViewLocked(*topic, complaints, len(complaints), now.AddDate(0, 0, -30), now, true)
	view.Share = 0
	return view, nil
}

func (s *Store) MergeTopics(topicIDs []string, name string) (TopicView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(topicIDs) < 2 {
		return TopicView{}, errors.New("请至少选择两个主题进行合并")
	}
	indexes := make([]int, 0, len(topicIDs))
	seen := map[string]bool{}
	for _, id := range topicIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		found := -1
		for i := range s.data.Topics {
			if s.data.Topics[i].ID == id {
				found = i
				break
			}
		}
		if found < 0 {
			return TopicView{}, fmt.Errorf("主题 %s 不存在", id)
		}
		indexes = append(indexes, found)
	}
	if len(indexes) < 2 {
		return TopicView{}, errors.New("请至少选择两个不同主题")
	}
	category := s.data.Topics[indexes[0]].Category
	for _, index := range indexes[1:] {
		if s.data.Topics[index].Category != category {
			return TopicView{}, errors.New("只能合并同一归因分类下的主题")
		}
	}
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > 40 {
		return TopicView{}, errors.New("主题名称不能超过 40 个字")
	}

	backup := cloneData(s.data)
	target := &s.data.Topics[indexes[0]]
	targetID := target.ID
	mergeIDs := map[string]bool{}
	for _, index := range indexes[1:] {
		source := s.data.Topics[index]
		mergeIDs[source.ID] = true
		target.ClusterKeys = appendUniqueAll(target.ClusterKeys, source.ClusterKeys)
		target.Keywords = appendUniqueAll(target.Keywords, source.Keywords)
		target.Notes = append(target.Notes, source.Notes...)
	}
	for i := range s.data.Complaints {
		if mergeIDs[s.data.Complaints[i].TopicID] {
			s.data.Complaints[i].TopicID = target.ID
		}
	}
	if name != "" {
		target.Name = name
	}
	target.Manual = true
	target.UpdatedAt = time.Now()
	kept := s.data.Topics[:0]
	for _, topic := range s.data.Topics {
		if mergeIDs[topic.ID] {
			continue
		}
		kept = append(kept, topic)
	}
	s.data.Topics = kept
	if err := s.saveLocked(); err != nil {
		s.data = backup
		return TopicView{}, err
	}
	complaints := make([]Complaint, 0)
	for _, complaint := range s.data.Complaints {
		if complaint.TopicID == targetID {
			complaints = append(complaints, complaint)
		}
	}
	var merged *Topic
	for i := range s.data.Topics {
		if s.data.Topics[i].ID == targetID {
			merged = &s.data.Topics[i]
			break
		}
	}
	if merged == nil {
		return TopicView{}, errors.New("合并后主题不存在")
	}
	now := time.Now()
	return s.topicViewLocked(*merged, complaints, len(complaints), now.AddDate(0, 0, -30), now, true), nil
}

func (s *Store) AddNote(id, content, author string) (Note, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	content = strings.TrimSpace(content)
	if content == "" {
		return Note{}, errors.New("备注内容不能为空")
	}
	if utf8.RuneCountInString(content) > 2000 {
		return Note{}, errors.New("备注不能超过 2000 个字")
	}
	author = strings.TrimSpace(author)
	if author == "" {
		author = "运营人员"
	}
	index := -1
	for i := range s.data.Topics {
		if s.data.Topics[i].ID == id {
			index = i
			break
		}
	}
	if index < 0 {
		return Note{}, errors.New("主题不存在")
	}
	backup := cloneData(s.data)
	note := Note{ID: newID("n"), Content: content, Author: author, CreatedAt: time.Now()}
	topic := &s.data.Topics[index]
	topic.Notes = append(topic.Notes, note)
	topic.UpdatedAt = note.CreatedAt
	topic.Manual = true
	if err := s.saveLocked(); err != nil {
		s.data = backup
		return Note{}, err
	}
	return note, nil
}

func cloneData(data StoreData) StoreData {
	clone := StoreData{
		Version:    data.Version,
		Complaints: append([]Complaint(nil), data.Complaints...),
		Topics:     make([]Topic, len(data.Topics)),
		Imports:    append([]ImportBatch(nil), data.Imports...),
	}
	for i, topic := range data.Topics {
		topic.ClusterKeys = append([]string(nil), topic.ClusterKeys...)
		topic.Keywords = append([]string(nil), topic.Keywords...)
		topic.Notes = append([]Note(nil), topic.Notes...)
		clone.Topics[i] = topic
	}
	return clone
}

func appendUnique(values []string, value string) []string {
	for _, item := range values {
		if item == value {
			return values
		}
	}
	return append(values, value)
}

func appendUniqueAll(values, additions []string) []string {
	for _, value := range additions {
		values = appendUnique(values, value)
	}
	return values
}
