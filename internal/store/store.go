package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"callnotes/internal/domain"
)

var ErrNotFound = errors.New("记录不存在")

type Store struct {
	mu   sync.RWMutex
	path string
	data domain.Data
}

type SearchHit struct {
	Kind       string          `json:"kind"`
	CallID     string          `json:"callId"`
	CallTitle  string          `json:"callTitle"`
	FieldKey   domain.FieldKey `json:"fieldKey,omitempty"`
	FieldLabel string          `json:"fieldLabel,omitempty"`
	SegmentID  string          `json:"segmentId,omitempty"`
	Speaker    string          `json:"speaker,omitempty"`
	Text       string          `json:"text"`
	Match      string          `json:"match"`
	StartMs    int             `json:"startMs,omitempty"`
	Version    int             `json:"version"`
}

func New(path string) (*Store, error) {
	store := &Store{path: path, data: domain.Data{Calls: []domain.Call{}}}
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取数据文件: %w", err)
	}
	if len(content) == 0 {
		return store, nil
	}
	if err := json.Unmarshal(content, &store.data); err != nil {
		return nil, fmt.Errorf("解析数据文件: %w", err)
	}
	if store.data.Calls == nil {
		store.data.Calls = []domain.Call{}
	}
	return store, nil
}

func (s *Store) Seed(calls []domain.Call) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.data.Calls) > 0 {
		return nil
	}
	s.data.Calls = calls
	return s.saveLocked()
}

func (s *Store) List() []domain.CallSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]domain.CallSummary, 0, len(s.data.Calls))
	for _, call := range s.data.Calls {
		result = append(result, domain.CallSummary{
			ID: call.ID, Title: call.Title, Customer: call.Customer,
			Company: call.Company, Owner: call.Owner, UpdatedAt: call.UpdatedAt,
			CurrentVersion: call.CurrentVersion, Fields: cloneFields(call.Fields),
		})
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].UpdatedAt > result[j].UpdatedAt
	})
	return result
}

func (s *Store) Get(id string) (domain.Call, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	index := s.indexLocked(id)
	if index < 0 {
		return domain.Call{}, ErrNotFound
	}
	return cloneCall(s.data.Calls[index]), nil
}

func (s *Store) Create(call domain.Call) (domain.Call, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.indexLocked(call.ID) >= 0 {
		return domain.Call{}, errors.New("通话编号已存在")
	}
	s.data.Calls = append(s.data.Calls, cloneCall(call))
	if err := s.saveLocked(); err != nil {
		s.data.Calls = s.data.Calls[:len(s.data.Calls)-1]
		return domain.Call{}, err
	}
	return cloneCall(call), nil
}

func (s *Store) Update(id string, mutate func(*domain.Call) error) (domain.Call, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.indexLocked(id)
	if index < 0 {
		return domain.Call{}, ErrNotFound
	}
	original := cloneCall(s.data.Calls[index])
	if err := mutate(&s.data.Calls[index]); err != nil {
		s.data.Calls[index] = original
		return domain.Call{}, err
	}
	s.data.Calls[index].UpdatedAt = domain.Now()
	if err := s.saveLocked(); err != nil {
		s.data.Calls[index] = original
		return domain.Call{}, err
	}
	return cloneCall(s.data.Calls[index]), nil
}

func (s *Store) Search(query, callID string) []SearchHit {
	s.mu.RLock()
	defer s.mu.RUnlock()
	query = strings.TrimSpace(query)
	if query == "" {
		return []SearchHit{}
	}
	lower := strings.ToLower(query)
	hits := make([]SearchHit, 0)
	for _, call := range s.data.Calls {
		if callID != "" && call.ID != callID {
			continue
		}
		for _, field := range call.Fields {
			text := field.Value
			if field.Evidence != nil && !strings.Contains(strings.ToLower(text), lower) &&
				strings.Contains(strings.ToLower(field.Evidence.Quote), lower) {
				text = field.Evidence.Quote
			}
			if text == "" || !strings.Contains(strings.ToLower(text), lower) {
				continue
			}
			hit := SearchHit{
				Kind: "field", CallID: call.ID, CallTitle: call.Title,
				FieldKey: field.Key, FieldLabel: field.Label, Text: text,
				Match: query, Version: call.CurrentVersion,
			}
			if field.Evidence != nil {
				hit.SegmentID = field.Evidence.SegmentID
				hit.Speaker = field.Evidence.Speaker
				hit.StartMs = field.Evidence.StartMs
				hit.Version = field.Evidence.Version
			}
			hits = append(hits, hit)
		}
		if len(call.Versions) == 0 {
			continue
		}
		version := call.Versions[len(call.Versions)-1]
		for _, segment := range version.Segments {
			if !strings.Contains(strings.ToLower(segment.Text), lower) {
				continue
			}
			hits = append(hits, SearchHit{
				Kind: "transcript", CallID: call.ID, CallTitle: call.Title,
				SegmentID: segment.ID, Speaker: segment.Speaker, Text: segment.Text,
				Match: query, StartMs: segment.StartMs, Version: version.Number,
			})
		}
	}
	if len(hits) > 60 {
		hits = hits[:60]
	}
	return hits
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("创建数据目录: %w", err)
	}
	content, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化数据: %w", err)
	}
	temp := s.path + ".tmp"
	if err := os.WriteFile(temp, content, 0o644); err != nil {
		return fmt.Errorf("写入临时数据: %w", err)
	}
	if err := os.Rename(temp, s.path); err != nil {
		return fmt.Errorf("替换数据文件: %w", err)
	}
	return nil
}

func (s *Store) indexLocked(id string) int {
	for index := range s.data.Calls {
		if s.data.Calls[index].ID == id {
			return index
		}
	}
	return -1
}

func cloneCall(call domain.Call) domain.Call {
	clone := call
	clone.Fields = cloneFields(call.Fields)
	clone.Audit = append([]domain.AuditEntry(nil), call.Audit...)
	clone.Versions = make([]domain.TranscriptVersion, len(call.Versions))
	for index, version := range call.Versions {
		clone.Versions[index] = version
		clone.Versions[index].Segments = append([]domain.Segment(nil), version.Segments...)
	}
	return clone
}

func cloneFields(fields []domain.Field) []domain.Field {
	result := make([]domain.Field, len(fields))
	copy(result, fields)
	for index := range result {
		if result[index].Evidence != nil {
			evidence := *result[index].Evidence
			result[index].Evidence = &evidence
		}
	}
	return result
}
