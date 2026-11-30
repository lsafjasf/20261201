package service

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"socialcopy/internal/copycheck"
	"socialcopy/internal/domain"
	"socialcopy/internal/mockgen"
	"socialcopy/internal/rules"
	"socialcopy/internal/store"
)

var (
	ErrInvalidInput = errors.New("invalid input")
	ErrRuleVersion  = errors.New("rule version not found")
)

var requiredFactKeys = []string{"product", "audience", "feature", "offer", "url"}

type Service struct {
	store *store.Store
	rules *rules.Book
}

type CreateInput struct {
	Title string        `json:"title"`
	Brief string        `json:"brief"`
	Facts []domain.Fact `json:"facts"`
}

type UpdateInput struct {
	Content          string `json:"content"`
	ExpectedRevision int64  `json:"expectedRevision"`
}

func New(st *store.Store, book *rules.Book) *Service {
	return &Service{store: st, rules: book}
}

func (s *Service) List() []domain.CampaignSummary {
	return s.store.List()
}

func (s *Service) Get(id string) (domain.Campaign, error) {
	return s.store.Get(id)
}

func (s *Service) ActiveRules() domain.RuleVersion {
	return s.rules.Active()
}

func (s *Service) RuleSummaries() []domain.RuleSummary {
	return s.rules.Summaries()
}

func (s *Service) RuleVersion(version string) (domain.RuleVersion, error) {
	value, ok := s.rules.Get(version)
	if !ok {
		return domain.RuleVersion{}, ErrRuleVersion
	}
	return value, nil
}

func (s *Service) Create(input CreateInput) (domain.Campaign, error) {
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return domain.Campaign{}, fmt.Errorf("%w: 项目名称不能为空", ErrInvalidInput)
	}
	if len([]rune(title)) > 80 {
		return domain.Campaign{}, fmt.Errorf("%w: 项目名称不能超过 80 字符", ErrInvalidInput)
	}
	facts, err := normalizeFacts(input.Facts)
	if err != nil {
		return domain.Campaign{}, err
	}
	now := time.Now().UTC()
	active := s.rules.Active()
	campaign := domain.Campaign{
		ID:        newID(),
		Title:     title,
		Brief:     strings.TrimSpace(input.Brief),
		Facts:     facts,
		Variants:  mockgen.GenerateAll(facts, active),
		Revision:  1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.applyChecks(&campaign)
	return s.store.Create(campaign)
}

func (s *Service) UpdateChannel(campaignID, channel string, input UpdateInput) (domain.Campaign, error) {
	if len([]rune(input.Content)) > 10000 {
		return domain.Campaign{}, fmt.Errorf("%w: 文案不能超过 10000 字符", ErrInvalidInput)
	}
	return s.store.Update(campaignID, input.ExpectedRevision, func(campaign *domain.Campaign) error {
		index := -1
		for i := range campaign.Variants {
			if campaign.Variants[i].Channel == channel {
				index = i
				break
			}
		}
		if index < 0 {
			return store.ErrChannelNotFound
		}
		variant := &campaign.Variants[index]
		ruleVersion, ok := s.rules.Get(variant.RulesVersion)
		if !ok {
			return fmt.Errorf("%w: %s", ErrRuleVersion, variant.RulesVersion)
		}
		variant.Content = input.Content
		variant.Check = copycheck.CheckVariant(variant.Content, ruleVersion.Channels[variant.Channel])
		variant.UpdatedAt = time.Now().UTC()
		campaign.AngleReview = copycheck.ReviewAngles(campaign.Variants)
		return nil
	})
}

func (s *Service) applyChecks(campaign *domain.Campaign) {
	for i := range campaign.Variants {
		variant := &campaign.Variants[i]
		ruleVersion, ok := s.rules.Get(variant.RulesVersion)
		if !ok {
			continue
		}
		variant.Check = copycheck.CheckVariant(variant.Content, ruleVersion.Channels[variant.Channel])
	}
	campaign.AngleReview = copycheck.ReviewAngles(campaign.Variants)
}

func normalizeFacts(facts []domain.Fact) ([]domain.Fact, error) {
	values := make(map[string]domain.Fact, len(facts))
	for _, fact := range facts {
		key := strings.TrimSpace(fact.Key)
		value := strings.TrimSpace(fact.Value)
		if key == "" || value == "" {
			return nil, fmt.Errorf("%w: 共享事实的键和值都不能为空", ErrInvalidInput)
		}
		if _, exists := values[key]; exists {
			return nil, fmt.Errorf("%w: 共享事实 %s 重复", ErrInvalidInput, key)
		}
		label := strings.TrimSpace(fact.Label)
		if label == "" {
			label = key
		}
		values[key] = domain.Fact{Key: key, Label: label, Value: value}
	}
	result := make([]domain.Fact, 0, len(requiredFactKeys))
	for _, key := range requiredFactKeys {
		fact, ok := values[key]
		if !ok {
			return nil, fmt.Errorf("%w: 缺少共享事实 %s", ErrInvalidInput, key)
		}
		result = append(result, fact)
	}
	parsed, err := url.ParseRequestURI(result[4].Value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("%w: 落地页必须是完整的 http(s) 链接", ErrInvalidInput)
	}
	return result, nil
}

func newID() string {
	bytes := make([]byte, 6)
	if _, err := rand.Read(bytes); err != nil {
		return fmt.Sprintf("cmp-%d", time.Now().UnixNano())
	}
	return "cmp-" + hex.EncodeToString(bytes)
}
