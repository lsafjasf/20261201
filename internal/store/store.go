package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"sourced-report/internal/report"
)

var ErrNotFound = errors.New("报告不存在")

type Store struct {
	mu      sync.RWMutex
	path    string
	reports map[string]*report.Report
}

type diskData struct {
	Reports []*report.Report `json:"reports"`
}

func Open(path string) (*Store, error) {
	s := &Store{
		path:    path,
		reports: make(map[string]*report.Report),
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		seeded := seedReports(time.Now().UTC())
		for _, item := range seeded {
			s.reports[item.ID] = item
		}
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取数据文件: %w", err)
	}
	if len(data) == 0 {
		return s, nil
	}
	var payload diskData
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("解析数据文件: %w", err)
	}
	for _, item := range payload.Reports {
		if item == nil || item.ID == "" {
			continue
		}
		copy := clone(item)
		report.Normalize(copy)
		s.reports[copy.ID] = copy
	}
	return s, nil
}

func (s *Store) List() []*report.Report {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]*report.Report, 0, len(s.reports))
	for _, item := range s.reports {
		result = append(result, clone(item))
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].UpdatedAt.After(result[j].UpdatedAt)
	})
	return result
}

func (s *Store) Get(id string) (*report.Report, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.reports[id]
	if !ok {
		return nil, ErrNotFound
	}
	return clone(item), nil
}

func (s *Store) Create(input *report.Report) (*report.Report, error) {
	if input == nil {
		return nil, errors.New("报告内容为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	item := clone(input)
	item.ID = report.NewID("report")
	for s.reports[item.ID] != nil {
		item.ID = report.NewID("report")
	}
	item.CreatedAt = now
	item.EnsureShape(now)
	report.Normalize(item)

	s.reports[item.ID] = item
	if err := s.saveLocked(); err != nil {
		delete(s.reports, item.ID)
		return nil, err
	}
	return clone(item), nil
}

func (s *Store) Update(id string, input *report.Report) (*report.Report, error) {
	if input == nil {
		return nil, errors.New("报告内容为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	previous, ok := s.reports[id]
	if !ok {
		return nil, ErrNotFound
	}
	now := time.Now().UTC()
	item := clone(input)
	item.ID = id
	item.CreatedAt = previous.CreatedAt
	item.EnsureShape(now)
	report.Normalize(item)

	s.reports[id] = item
	if err := s.saveLocked(); err != nil {
		s.reports[id] = previous
		return nil, err
	}
	return clone(item), nil
}

func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	previous, ok := s.reports[id]
	if !ok {
		return ErrNotFound
	}
	delete(s.reports, id)
	if err := s.saveLocked(); err != nil {
		s.reports[id] = previous
		return err
	}
	return nil
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("创建数据目录: %w", err)
	}
	payload := diskData{Reports: make([]*report.Report, 0, len(s.reports))}
	for _, item := range s.reports {
		payload.Reports = append(payload.Reports, clone(item))
	}
	sort.Slice(payload.Reports, func(i, j int) bool {
		return payload.Reports[i].UpdatedAt.After(payload.Reports[j].UpdatedAt)
	})
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".reports-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时数据文件: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("写入临时数据文件: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("同步数据文件: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("替换数据文件: %w", err)
	}
	return nil
}

func clone(input *report.Report) *report.Report {
	if input == nil {
		return nil
	}
	result := *input
	result.Paragraphs = append([]report.Paragraph(nil), input.Paragraphs...)
	result.Sources = append([]report.Source(nil), input.Sources...)
	return &result
}
