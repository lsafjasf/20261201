package store

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"churnlens/internal/classifier"
	"churnlens/internal/domain"
)

type Adjustment struct {
	PrimaryReason    string   `json:"primaryReason"`
	SecondaryReasons []string `json:"secondaryReasons"`
	Note             string   `json:"note"`
	Actor            string   `json:"actor"`
}

func (s *Store) ensureSeedVersions() error {
	if len(s.users) == 0 {
		return nil
	}
	oldConfig := domain.EngineConfig{
		Strategy: classifier.StrategyHybrid, RuleVersion: classifier.RuleV202610, ModelVersion: classifier.ModelV2,
	}
	currentConfig := classifier.DefaultConfig()
	for _, user := range s.users {
		churnAt, err := time.Parse("2006-01-02", user.ChurnDate)
		if err != nil {
			return fmt.Errorf("解析用户 %s 流失日期: %w", user.ID, err)
		}
		firstAt := churnAt.Add(3 * 24 * time.Hour)
		first, err := classifier.Analyze(user, oldConfig, firstAt)
		if err != nil {
			return err
		}
		first.ID = versionID(user.ID, 1)
		first.Version = 1
		first.ChangeSummary = "首次自动归因，建立初始结论。"
		s.versions = append(s.versions, first)

		secondAt := churnAt.Add(12 * 24 * time.Hour)
		second, err := classifier.Analyze(user, currentConfig, secondAt)
		if err != nil {
			return err
		}
		if second.Fingerprint() == first.Fingerprint() {
			continue
		}
		second.ID = versionID(user.ID, 2)
		second.Version = 2
		second.BasedOnVersionID = first.ID
		second.ChangeSummary = describeChange(first, second)
		s.versions = append(s.versions, second)
	}
	return s.persistLocked()
}

func (s *Store) AnalyzeAndAppend(userID string, cfg domain.EngineConfig, note, actor string) (domain.Classification, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	user, ok := s.usersByID[userID]
	if !ok {
		return domain.Classification{}, false, ErrNotFound
	}
	createdAt := s.now().UTC()
	next, err := classifier.Analyze(user, cfg, createdAt)
	if err != nil {
		return domain.Classification{}, false, err
	}
	if actor == "" {
		actor = "系统任务"
	}
	next.Note = strings.TrimSpace(note)
	next.Actor = actor

	latest, found := s.latestLocked(userID)
	if found && next.Fingerprint() == latest.Fingerprint() &&
		next.Strategy == latest.Strategy &&
		next.RuleVersion == latest.RuleVersion &&
		next.ModelVersion == latest.ModelVersion &&
		next.Note == latest.Note {
		return latest, false, ErrNoChange
	}
	if found {
		next.Version = latest.Version + 1
		next.BasedOnVersionID = latest.ID
		next.ChangeSummary = describeChange(latest, next)
	} else {
		next.Version = 1
		next.ChangeSummary = "首次自动归因，建立初始结论。"
	}
	next.ID = versionID(userID, next.Version)
	if err := s.appendLocked(next); err != nil {
		return domain.Classification{}, false, err
	}
	return next, true, nil
}

func (s *Store) Adjust(userID string, input Adjustment) (domain.Classification, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := s.adjustLocked(userID, input, s.now().UTC())
	if err != nil {
		return domain.Classification{}, err
	}
	if err := s.appendLocked(next); err != nil {
		return domain.Classification{}, err
	}
	return next, nil
}

func (s *Store) adjustLocked(userID string, input Adjustment, createdAt time.Time) (domain.Classification, error) {
	latest, found := s.latestLocked(userID)
	if !found {
		return domain.Classification{}, errors.New("该用户尚无自动归因版本，不能直接调整")
	}
	if !domain.ValidReason(input.PrimaryReason) {
		return domain.Classification{}, errors.New("请选择有效的主因")
	}
	if strings.TrimSpace(input.Note) == "" {
		return domain.Classification{}, errors.New("人工调整必须填写依据说明")
	}
	if len(input.SecondaryReasons) > 3 {
		return domain.Classification{}, errors.New("除主因外最多选择 3 个次因")
	}
	seen := map[string]bool{input.PrimaryReason: true}
	for _, code := range input.SecondaryReasons {
		if !domain.ValidReason(code) {
			return domain.Classification{}, fmt.Errorf("无效的次因 %q", code)
		}
		if seen[code] {
			return domain.Classification{}, errors.New("主因与次因不能重复")
		}
		seen[code] = true
	}

	next := domain.Classification{
		ID:               versionID(userID, latest.Version+1),
		UserID:           userID,
		Version:          latest.Version + 1,
		CreatedAt:        createdAt.UTC().Format(time.RFC3339),
		Strategy:         "manual",
		RuleVersion:      "human-review",
		ModelVersion:     "human-review",
		PrimaryReason:    input.PrimaryReason,
		BasedOnVersionID: latest.ID,
		Actor:            strings.TrimSpace(input.Actor),
		Note:             strings.TrimSpace(input.Note),
	}
	if next.Actor == "" {
		next.Actor = "运营人员"
	}

	codes := append([]string{input.PrimaryReason}, input.SecondaryReasons...)
	previousReasons := make(map[string]domain.Reason, len(latest.Reasons))
	for _, reason := range latest.Reasons {
		previousReasons[reason.Code] = reason
	}
	for index, code := range codes {
		reason, ok := previousReasons[code]
		if !ok {
			reason = domain.Reason{
				Code: code, Label: domain.ReasonLabel(code), Score: 70,
				Evidence: []domain.Evidence{},
			}
		}
		reason.Rank = index + 1
		if index == 0 {
			reason.Summary = "运营人工复核后确认主因：" + domain.ReasonLabel(code)
			reason.Evidence = append(reason.Evidence, domain.Evidence{
				Source: "manual", Kind: "review", Title: "人工复核依据",
				Detail: next.Note, ObservedAt: next.CreatedAt,
			})
		} else {
			reason.Summary = "运营人工复核后保留为次因：" + domain.ReasonLabel(code)
		}
		next.Reasons = append(next.Reasons, reason)
	}
	next.ChangeSummary = describeChange(latest, next)
	if next.Fingerprint() == latest.Fingerprint() {
		return domain.Classification{}, ErrNoChange
	}
	if next.Version == 0 {
		next.Version = 1
	}
	return next, nil
}

func (s *Store) appendLocked(version domain.Classification) error {
	originalLen := len(s.versions)
	s.versions = append(s.versions, version)
	if err := s.persistLocked(); err != nil {
		s.versions = s.versions[:originalLen]
		return err
	}
	return nil
}

func describeChange(previous, next domain.Classification) string {
	parts := make([]string, 0, 3)
	if previous.PrimaryReason != next.PrimaryReason {
		parts = append(parts, fmt.Sprintf("主因由%s调整为%s",
			domain.ReasonLabel(previous.PrimaryReason), domain.ReasonLabel(next.PrimaryReason)))
		if containsCode(next.SecondaryCodes(), previous.PrimaryReason) {
			parts = append(parts, fmt.Sprintf("原主因%s转为次因", domain.ReasonLabel(previous.PrimaryReason)))
		}
		if containsCode(previous.SecondaryCodes(), next.PrimaryReason) {
			parts = append(parts, fmt.Sprintf("%s由次因升为主因", domain.ReasonLabel(next.PrimaryReason)))
		}
	}
	oldSecondary := toSet(previous.SecondaryCodes())
	newSecondary := toSet(next.SecondaryCodes())
	added := make([]string, 0)
	removed := make([]string, 0)
	for _, code := range next.SecondaryCodes() {
		if !oldSecondary[code] && code != previous.PrimaryReason {
			added = append(added, domain.ReasonLabel(code))
		}
	}
	for _, code := range previous.SecondaryCodes() {
		if !newSecondary[code] && code != next.PrimaryReason {
			removed = append(removed, domain.ReasonLabel(code))
		}
	}
	if len(added) > 0 {
		parts = append(parts, "新增次因"+strings.Join(added, "、"))
	}
	if len(removed) > 0 {
		parts = append(parts, "移除次因"+strings.Join(removed, "、"))
	}
	if len(parts) == 0 {
		if next.Strategy == "manual" {
			return "人工复核确认结论，补充复核依据。"
		}
		return "归因引擎更新，结论与上一版本一致，保留新版本用于审计。"
	}
	if next.Strategy == "manual" {
		return "人工复核：" + strings.Join(parts, "；") + "。"
	}
	return strings.Join(parts, "；") + "。"
}

func containsCode(codes []string, target string) bool {
	for _, code := range codes {
		if code == target {
			return true
		}
	}
	return false
}

func toSet(values []string) map[string]bool {
	result := make(map[string]bool, len(values))
	for _, value := range values {
		result[value] = true
	}
	return result
}

func versionID(userID string, version int) string {
	return fmt.Sprintf("%s-v%02d", userID, version)
}
