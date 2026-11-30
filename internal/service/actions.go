package service

import (
	"errors"
	"fmt"
	"time"

	"freshness/internal/domain"
	"freshness/internal/store"
)

// CreateEntryRequest 新建条目入参。
type CreateEntryRequest struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Content       string   `json:"content"`
	CitationCount int      `json:"citationCount"`
	NextReviewAt  string   `json:"nextReviewAt"`
	SourceIDs     []string `json:"sourceIds"`
}

// CreateEntry 新建条目并立即进行一次新鲜度判定。
func (s *Service) CreateEntry(req CreateEntryRequest) (EntryView, error) {
	if req.Title == "" {
		return EntryView{}, errors.New("title 不能为空")
	}
	if _, err := time.Parse(time.RFC3339, req.NextReviewAt); err != nil {
		return EntryView{}, errors.New("nextReviewAt 必须是 RFC3339 时间")
	}

	err := s.store.Mutate(func(data *domain.StoreFile) error {
		if req.ID == "" {
			req.ID = fmt.Sprintf("kb-%03d", len(data.Entries)+1)
		}
		if idx, _ := store.FindEntry(data, req.ID); idx >= 0 {
			return errors.New("条目 ID 已存在: " + req.ID)
		}

		now := s.now()
		refs := make([]domain.SourceRef, 0, len(req.SourceIDs))
		for _, sid := range req.SourceIDs {
			si, src := store.FindSource(data, sid)
			if si < 0 {
				return errors.New("来源不存在: " + sid)
			}
			refs = append(refs, domain.SourceRef{
				SourceID: src.ID, Title: src.Title,
				CitedVersion: src.Version, CitedVersionTime: src.VersionTime,
			})
		}

		entry := domain.Entry{
			ID: req.ID, Title: req.Title, Content: req.Content,
			CitationCount: req.CitationCount,
			CreatedAt:     now.Format(time.RFC3339),
			NextReviewAt:  req.NextReviewAt,
			Sources:       refs,
		}
		data.Entries = append(data.Entries, entry)
		idx := len(data.Entries) - 1
		return s.evaluateAndPersist(data, idx, "create", domain.TriggerAuto, "新建条目并首次判定", "user")
	})
	if err != nil {
		return EntryView{}, err
	}
	return s.EvaluateOne(req.ID)
}

// ReviewRequest 人工复核入参。
type ReviewRequest struct {
	Decision  string `json:"decision"`  // confirm | expire
	ValidDays int    `json:"validDays"` // 人工确认有效天数
	Note      string `json:"note"`
	By        string `json:"by"`
}

// Review 写入人工确认，其有效期优先于自动判断；
// 若条目因来源更新被重开，复核会同时清除重开标记。
func (s *Service) Review(id string, req ReviewRequest) (EntryView, error) {
	if req.Decision != domain.ManualConfirm && req.Decision != domain.ManualExpire {
		return EntryView{}, errors.New("decision 必须是 confirm 或 expire")
	}
	if req.ValidDays <= 0 {
		req.ValidDays = 180
	}
	if req.By == "" {
		req.By = "reviewer@example.com"
	}

	err := s.store.Mutate(func(data *domain.StoreFile) error {
		idx, entry := store.FindEntry(data, id)
		if idx < 0 {
			return errors.New("条目不存在: " + id)
		}
		now := s.now()
		hasDrift := len(s.engine.Evaluate(*entry, now).DriftNote) > 0
		entry.Manual = &domain.ManualOverride{
			Active:        true,
			Decision:      req.Decision,
			ValidUntil:    now.AddDate(0, 0, req.ValidDays).Format(time.RFC3339),
			Note:          req.Note,
			By:            req.By,
			At:            now.Format(time.RFC3339),
			ResolvedDrift: hasDrift,
		}
		entry.Reopened = false
		data.Entries[idx] = *entry

		decisionText := "人工确认仍然有效"
		if req.Decision == domain.ManualExpire {
			decisionText = "人工标记为可能过期"
		}
		detail := fmt.Sprintf("%s，有效期 %d 天。%s", decisionText, req.ValidDays, req.Note)
		return s.evaluateAndPersist(data, idx, "manual_review", domain.TriggerManual, detail, req.By)
	})
	if err != nil {
		return EntryView{}, err
	}
	return s.EvaluateOne(id)
}

// ClearManual 撤销人工确认，使条目回到自动规则判定。
func (s *Service) ClearManual(id string) (EntryView, error) {
	err := s.store.Mutate(func(data *domain.StoreFile) error {
		idx, entry := store.FindEntry(data, id)
		if idx < 0 {
			return errors.New("条目不存在: " + id)
		}
		entry.Manual = nil
		data.Entries[idx] = *entry
		return s.evaluateAndPersist(data, idx, "clear_manual", domain.TriggerAuto, "撤销人工确认，恢复自动判断", "user")
	})
	if err != nil {
		return EntryView{}, err
	}
	return s.EvaluateOne(id)
}
