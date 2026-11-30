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
	mu         sync.RWMutex
	dir        string
	scenarios  []Scenario
	knowledge  []KnowledgeEntry
	adoptions  []Adoption
	candidates []Candidate
	now        func() time.Time
}

func NewStore(dir string) (*Store, error) {
	store := &Store{dir: dir, now: time.Now}
	if err := loadJSON(filepath.Join(dir, "scenarios.json"), &store.scenarios); err != nil {
		return nil, fmt.Errorf("load scenarios: %w", err)
	}
	if err := loadJSON(filepath.Join(dir, "knowledge.json"), &store.knowledge); err != nil {
		return nil, fmt.Errorf("load knowledge: %w", err)
	}
	if err := loadJSON(filepath.Join(dir, "adoptions.json"), &store.adoptions); err != nil {
		return nil, fmt.Errorf("load adoptions: %w", err)
	}
	if err := loadJSON(filepath.Join(dir, "candidates.json"), &store.candidates); err != nil {
		return nil, fmt.Errorf("load candidates: %w", err)
	}
	return store, nil
}

func (s *Store) Bootstrap() Bootstrap {
	s.mu.RLock()
	defer s.mu.RUnlock()

	knowledge := append([]KnowledgeEntry(nil), s.knowledge...)
	sortKnowledge(knowledge, s.scenarios)
	adoptions := append([]Adoption(nil), s.adoptions...)
	sort.SliceStable(adoptions, func(i, j int) bool {
		return adoptions[i].AdoptedAt.After(adoptions[j].AdoptedAt)
	})
	candidates := append([]Candidate(nil), s.candidates...)
	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].SubmittedAt.After(candidates[j].SubmittedAt)
	})

	scenarios := append([]Scenario(nil), s.scenarios...)
	sort.SliceStable(scenarios, func(i, j int) bool { return scenarios[i].Order < scenarios[j].Order })

	return Bootstrap{
		Scenarios:  scenarios,
		Knowledge:  knowledge,
		Adoptions:  adoptions,
		Candidates: candidates,
		Stats:      s.statsLocked(),
		Model: MockTrace{
			Provider: mockProvider,
			Model:    mockModel,
			Intent:   "本地规则匹配",
		},
		ServerTime: s.now(),
	}
}

func (s *Store) Match(message string) MatchResult {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return matchKnowledge(message, s.scenarios, s.knowledge, s.now())
}

func (s *Store) Adopt(knowledgeID, customerMessage, adoptedBy string) (Adoption, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if strings.TrimSpace(knowledgeID) == "" {
		return Adoption{}, errors.New("请选择要采纳的知识版本")
	}
	var selected *KnowledgeEntry
	for i := range s.knowledge {
		if s.knowledge[i].ID == knowledgeID && s.knowledge[i].Status == "published" {
			selected = &s.knowledge[i]
			break
		}
	}
	if selected == nil {
		return Adoption{}, errors.New("知识条目不存在或已停用")
	}
	if strings.TrimSpace(adoptedBy) == "" {
		adoptedBy = "陈然"
	}

	now := s.now()
	status := "current"
	reason := ""
	var newer *KnowledgeEntry
	for i := range s.knowledge {
		entry := &s.knowledge[i]
		if entry.QuestionID != selected.QuestionID || entry.Status != "published" || entry.ID == selected.ID {
			continue
		}
		if newer == nil || compareVersions(entry.PolicyVersion, newer.PolicyVersion) > 0 {
			newer = entry
		}
	}
	if newer != nil && (compareVersions(newer.PolicyVersion, selected.PolicyVersion) > 0 || newer.UpdatedAt.After(selected.UpdatedAt)) {
		status = "needs_review"
		reason = fmt.Sprintf("同题知识存在 %s（%s 更新），原回复引用了 %s，请人工复核。",
			newer.PolicyVersion, newer.UpdatedAt.Format("2006-01-02 15:04"), selected.PolicyVersion)
	}

	adoption := Adoption{
		ID:                    makeID("ad"),
		QuestionID:            selected.QuestionID,
		KnowledgeID:           selected.ID,
		Reference:             selected.Reference,
		PolicyVersion:         selected.PolicyVersion,
		Question:              selected.Question,
		AnswerSnapshot:        selected.Answer,
		PolicySummarySnapshot: selected.Summary,
		CustomerMessage:       strings.TrimSpace(customerMessage),
		AdoptedBy:             adoptedBy,
		AdoptedAt:             now,
		SourceUpdatedAt:       selected.UpdatedAt,
		ReviewStatus:          status,
		ReviewReason:          reason,
	}
	s.adoptions = append(s.adoptions, adoption)
	if err := s.saveAdoptionsLocked(); err != nil {
		s.adoptions = s.adoptions[:len(s.adoptions)-1]
		return Adoption{}, err
	}
	return adoption, nil
}

func (s *Store) ReviewAdoption(id, note string) (Adoption, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.adoptions {
		if s.adoptions[i].ID != id {
			continue
		}
		now := s.now()
		s.adoptions[i].ReviewStatus = "reviewed"
		s.adoptions[i].ReviewedAt = &now
		if strings.TrimSpace(note) == "" {
			note = "已人工复核，保留原回复快照。"
		}
		s.adoptions[i].ReviewNote = strings.TrimSpace(note)
		s.adoptions[i].ReviewReason = "已完成人工复核，引用版本与原文快照保持可追溯。"
		if err := s.saveAdoptionsLocked(); err != nil {
			return Adoption{}, err
		}
		return s.adoptions[i], nil
	}
	return Adoption{}, errors.New("采纳记录不存在")
}

type PublishInput struct {
	QuestionID string
	Content    string
	Summary    string
	Owner      string
}

func (s *Store) Publish(input PublishInput) (PublishResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if strings.TrimSpace(input.Content) == "" {
		return PublishResult{}, errors.New("新版应答内容不能为空")
	}
	var latest *KnowledgeEntry
	for i := range s.knowledge {
		entry := &s.knowledge[i]
		if entry.QuestionID != input.QuestionID {
			continue
		}
		if latest == nil || compareVersions(entry.PolicyVersion, latest.PolicyVersion) > 0 {
			latest = entry
		}
	}
	if latest == nil {
		return PublishResult{}, errors.New("问题不存在")
	}

	now := s.now()
	version := nextVersion(latest.PolicyVersion)
	summary := strings.TrimSpace(input.Summary)
	if summary == "" {
		summary = latest.Summary
	}
	owner := strings.TrimSpace(input.Owner)
	if owner == "" {
		owner = "知识运营 · 顾清"
	}
	previousVersion := latest.PolicyVersion
	entry := KnowledgeEntry{
		ID:            makeID("kn"),
		QuestionID:    latest.QuestionID,
		Question:      latest.Question,
		ScenarioID:    latest.ScenarioID,
		PolicyVersion: version,
		Reference:     makeReference(now),
		Status:        "published",
		EffectiveAt:   now,
		UpdatedAt:     now,
		Summary:       summary,
		Answer:        strings.TrimSpace(input.Content),
		Keywords:      append([]string(nil), latest.Keywords...),
		Source:        fmt.Sprintf("《%s》%s", strings.Trim(latest.Question, "？?"), version),
		Owner:         owner,
	}

	for i := range s.knowledge {
		if s.knowledge[i].QuestionID == input.QuestionID {
			s.knowledge[i].Status = "superseded"
		}
	}
	s.knowledge = append(s.knowledge, entry)

	reviewCount := 0
	for i := range s.adoptions {
		adoption := &s.adoptions[i]
		if adoption.QuestionID != input.QuestionID {
			continue
		}
		adoption.ReviewStatus = "needs_review"
		adoption.ReviewReason = fmt.Sprintf("知识条目已更新至 %s，原回复引用 %s（%s），请复核。",
			version, adoption.PolicyVersion, adoption.Reference)
		reviewCount++
	}

	if err := s.saveKnowledgeLocked(); err != nil {
		return PublishResult{}, err
	}
	if err := s.saveAdoptionsLocked(); err != nil {
		return PublishResult{}, err
	}
	return PublishResult{
		Knowledge:       entry,
		PreviousVersion: previousVersion,
		ReviewCount:     reviewCount,
	}, nil
}

type CandidateInput struct {
	QuestionID  string
	KnowledgeID string
	Content     string
	Note        string
	SubmittedBy string
}

func (s *Store) SubmitCandidate(input CandidateInput) (Candidate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len([]rune(strings.TrimSpace(input.Content))) < 8 {
		return Candidate{}, errors.New("候选应答至少需要 8 个字")
	}
	publishedVersions := make(map[string]bool)
	for _, entry := range s.knowledge {
		if entry.QuestionID == input.QuestionID && entry.Status == "published" {
			publishedVersions[entry.PolicyVersion] = true
		}
	}
	if len(publishedVersions) > 1 && strings.TrimSpace(input.KnowledgeID) == "" {
		return Candidate{}, errors.New("同题存在多个政策版本，请明确选择候选引用的版本")
	}
	var selected *KnowledgeEntry
	for i := range s.knowledge {
		entry := &s.knowledge[i]
		if entry.QuestionID != input.QuestionID || entry.Status != "published" {
			continue
		}
		if input.KnowledgeID != "" && entry.ID != input.KnowledgeID {
			continue
		}
		if selected == nil || compareVersions(entry.PolicyVersion, selected.PolicyVersion) > 0 {
			selected = entry
		}
	}
	if selected == nil {
		return Candidate{}, errors.New("未找到关联的知识版本")
	}
	submittedBy := strings.TrimSpace(input.SubmittedBy)
	if submittedBy == "" {
		submittedBy = "陈然"
	}
	now := s.now()
	candidate := Candidate{
		ID:            makeID("cand"),
		QuestionID:    input.QuestionID,
		KnowledgeID:   selected.ID,
		Reference:     selected.Reference,
		PolicyVersion: selected.PolicyVersion,
		Content:       strings.TrimSpace(input.Content),
		Note:          strings.TrimSpace(input.Note),
		Status:        "pending_review",
		SubmittedBy:   submittedBy,
		SubmittedAt:   now,
	}
	s.candidates = append(s.candidates, candidate)
	if err := s.saveCandidatesLocked(); err != nil {
		s.candidates = s.candidates[:len(s.candidates)-1]
		return Candidate{}, err
	}
	return candidate, nil
}

func (s *Store) statsLocked() Stats {
	stats := Stats{
		Adoptions:      len(s.adoptions),
		Candidates:     len(s.candidates),
		KnowledgeItems: len(s.knowledge),
	}
	questions := make(map[string]map[string]bool)
	for _, entry := range s.knowledge {
		if entry.Status == "published" {
			if questions[entry.QuestionID] == nil {
				questions[entry.QuestionID] = make(map[string]bool)
			}
			questions[entry.QuestionID][entry.PolicyVersion] = true
		}
	}
	stats.Questions = len(questions)
	for _, versions := range questions {
		if len(versions) > 1 {
			stats.Conflicts++
		}
	}
	for _, adoption := range s.adoptions {
		if adoption.ReviewStatus == "needs_review" {
			stats.NeedsReview++
		}
	}
	return stats
}

func (s *Store) saveKnowledgeLocked() error {
	return writeJSONAtomic(filepath.Join(s.dir, "knowledge.json"), s.knowledge)
}

func (s *Store) saveAdoptionsLocked() error {
	return writeJSONAtomic(filepath.Join(s.dir, "adoptions.json"), s.adoptions)
}

func (s *Store) saveCandidatesLocked() error {
	return writeJSONAtomic(filepath.Join(s.dir, "candidates.json"), s.candidates)
}

func loadJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func writeJSONAtomic(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	temp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, path)
}

func sortKnowledge(knowledge []KnowledgeEntry, scenarios []Scenario) {
	order := make(map[string]int, len(scenarios))
	for _, scenario := range scenarios {
		order[scenario.ID] = scenario.Order
	}
	sort.SliceStable(knowledge, func(i, j int) bool {
		left, right := knowledge[i], knowledge[j]
		if order[left.ScenarioID] != order[right.ScenarioID] {
			return order[left.ScenarioID] < order[right.ScenarioID]
		}
		if left.QuestionID != right.QuestionID {
			return left.QuestionID < right.QuestionID
		}
		return compareVersions(left.PolicyVersion, right.PolicyVersion) > 0
	})
}

func makeID(prefix string) string {
	var random [4]byte
	_, _ = rand.Read(random[:])
	return fmt.Sprintf("%s-%s", prefix, hex.EncodeToString(random[:]))
}

func makeReference(now time.Time) string {
	var random [2]byte
	_, _ = rand.Read(random[:])
	return fmt.Sprintf("KB-REV-%s-%s", now.Format("2006"), strings.ToUpper(hex.EncodeToString(random[:])))
}
