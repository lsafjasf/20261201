package contentreview

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

type ServiceError struct {
	Code    string
	Message string
}

func (e *ServiceError) Error() string {
	return e.Message
}

type Service struct {
	mu       sync.Mutex
	catalog  *Catalog
	reviewer *Reviewer
	store    *FileStore
	state    State
	now      func() time.Time
}

type ArticleSummary struct {
	ID            string      `json:"id"`
	Title         string      `json:"title"`
	Type          string      `json:"type"`
	TypeLabel     string      `json:"typeLabel"`
	RuleVersionID string      `json:"ruleVersionId"`
	UpdatedAt     time.Time   `json:"updatedAt"`
	Stats         ReviewStats `json:"stats"`
	LatestRunID   string      `json:"latestRunId,omitempty"`
}

type ArticleDetail struct {
	Article     Article      `json:"article"`
	RuleVersion RuleVersion  `json:"ruleVersion"`
	TypeLabel   string       `json:"typeLabel"`
	Stats       ReviewStats  `json:"stats"`
	LatestRun   *ReviewRun   `json:"latestRun,omitempty"`
	Runs        []ReviewRun  `json:"runs"`
	Audits      []AuditEntry `json:"audits"`
}

type MetaResponse struct {
	Model        ModelInfo         `json:"model"`
	ArticleTypes []ArticleTypeInfo `json:"articleTypes"`
	RuleVersions []RuleVersion     `json:"ruleVersions"`
}

type ArticleInput struct {
	Title       string       `json:"title"`
	Type        string       `json:"type"`
	Body        string       `json:"body"`
	Attachments []Attachment `json:"attachments"`
}

type ArticleUpdate struct {
	Title       *string       `json:"title"`
	Type        *string       `json:"type"`
	Body        *string       `json:"body"`
	Attachments *[]Attachment `json:"attachments"`
}

type UpdateResult struct {
	Detail          ArticleDetail       `json:"detail"`
	ChangedChannels []Channel           `json:"changedChannels"`
	Run             *ReviewRun          `json:"run,omitempty"`
	AttachmentDiff  map[string][]string `json:"attachmentDiff,omitempty"`
}

func OpenService(catalogPath, statePath, seedPath string) (*Service, error) {
	catalog, err := LoadCatalog(catalogPath)
	if err != nil {
		return nil, err
	}
	store := NewFileStore(statePath)
	state, err := store.Load()
	if err != nil {
		return nil, err
	}
	service := &Service{
		catalog:  catalog,
		reviewer: NewReviewer(catalog),
		store:    store,
		state:    state,
		now:      time.Now,
	}
	if len(state.Articles) == 0 {
		if err := service.seed(seedPath); err != nil {
			return nil, err
		}
	}
	return service, nil
}

func (s *Service) Meta() MetaResponse {
	return MetaResponse{
		Model:        s.catalog.Model,
		ArticleTypes: s.catalog.ArticleTypes(),
		RuleVersions: s.catalog.Versions,
	}
}

func (s *Service) ListArticles() []ArticleSummary {
	s.mu.Lock()
	defer s.mu.Unlock()
	summaries := make([]ArticleSummary, 0, len(s.state.Articles))
	for index := range s.state.Articles {
		article := &s.state.Articles[index]
		version, _ := s.catalog.ActiveVersion(article.Type)
		versionID := ""
		label := article.Type
		if version != nil {
			versionID = version.ID
			label = version.TypeLabel
		}
		summaries = append(summaries, ArticleSummary{
			ID:            article.ID,
			Title:         article.Title,
			Type:          article.Type,
			TypeLabel:     label,
			RuleVersionID: versionID,
			UpdatedAt:     article.UpdatedAt,
			Stats:         CalculateStats(article.Findings, len(article.Conflicts)),
			LatestRunID:   article.LatestRunID,
		})
	}
	sort.SliceStable(summaries, func(left, right int) bool {
		return summaries[left].UpdatedAt.After(summaries[right].UpdatedAt)
	})
	return summaries
}

func (s *Service) GetArticle(id string) (ArticleDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.detail(id)
}

func (s *Service) CreateArticle(input ArticleInput) (ArticleDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.validateArticleInput(&input); err != nil {
		return ArticleDetail{}, err
	}
	now := s.now().UTC()
	article := Article{
		ID:          makeID("art", fmt.Sprintf("%s|%s|%d", input.Title, now.Format(time.RFC3339Nano), len(s.state.Articles))),
		Title:       strings.TrimSpace(input.Title),
		Type:        input.Type,
		Body:        input.Body,
		Attachments: normalizeAttachments(input.Attachments, now),
		Findings:    []Finding{},
		Conflicts:   []Conflict{},
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	version, err := s.catalog.ActiveVersion(article.Type)
	if err != nil {
		return ArticleDetail{}, err
	}
	run := s.reviewer.Review(&article, version, nil, "initial")
	s.state.Articles = append(s.state.Articles, article)
	s.state.Runs = append(s.state.Runs, run)
	if err := s.save(); err != nil {
		return ArticleDetail{}, err
	}
	return s.detail(article.ID)
}

func (s *Service) UpdateArticle(id string, input ArticleUpdate) (UpdateResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.articleIndex(id)
	if index < 0 {
		return UpdateResult{}, &ServiceError{Code: "article_not_found", Message: "文章不存在"}
	}
	if input.Title != nil && strings.TrimSpace(*input.Title) == "" {
		return UpdateResult{}, &ServiceError{Code: "title_required", Message: "文章标题不能为空"}
	}
	if input.Attachments != nil && len(*input.Attachments) > 20 {
		return UpdateResult{}, &ServiceError{Code: "too_many_attachments", Message: "单篇文章最多支持 20 个附件"}
	}
	if input.Type != nil {
		trimmed := strings.TrimSpace(*input.Type)
		input.Type = &trimmed
	}
	article := &s.state.Articles[index]
	previousTitle, previousBody := article.Title, article.Body
	previousType := article.Type
	previousAttachments := article.Attachments
	changed := map[Channel]bool{}
	if input.Title != nil && *input.Title != article.Title {
		article.Title = strings.TrimSpace(*input.Title)
		changed[ChannelContent] = true
	}
	if input.Body != nil && *input.Body != article.Body {
		article.Body = *input.Body
		changed[ChannelContent] = true
	}
	if input.Type != nil && *input.Type != article.Type {
		article.Type = *input.Type
		changed[ChannelContent] = true
		changed[ChannelAttachments] = true
	}
	if input.Attachments != nil {
		attachments := normalizeAttachments(*input.Attachments, s.now().UTC())
		if !sameAttachments(previousAttachments, attachments) {
			article.Attachments = attachments
			changed[ChannelAttachments] = true
		}
	}
	version, err := s.catalog.ActiveVersion(article.Type)
	if err != nil {
		article.Title = previousTitle
		article.Body = previousBody
		article.Type = previousType
		article.Attachments = previousAttachments
		return UpdateResult{}, err
	}
	if len(changed) == 0 {
		detail, detailErr := s.detail(article.ID)
		return UpdateResult{Detail: detail, ChangedChannels: []Channel{}}, detailErr
	}
	now := s.now().UTC()
	article.UpdatedAt = now
	channels := make([]Channel, 0, 2)
	if changed[ChannelContent] {
		channels = append(channels, ChannelContent)
	}
	if changed[ChannelAttachments] {
		channels = append(channels, ChannelAttachments)
	}
	trigger := "content_update"
	if len(channels) == 2 {
		trigger = "content_and_attachment_update"
	} else if channels[0] == ChannelAttachments {
		trigger = "attachment_update"
	}
	if input.Type != nil && *input.Type != previousType {
		trigger = "type_or_version_update"
	}
	run := s.reviewer.Review(article, version, channels, trigger)
	s.state.Runs = append(s.state.Runs, run)
	if err := s.save(); err != nil {
		return UpdateResult{}, err
	}
	detail, err := s.detail(article.ID)
	if err != nil {
		return UpdateResult{}, err
	}
	return UpdateResult{
		Detail:          detail,
		ChangedChannels: channels,
		Run:             &run,
		AttachmentDiff:  diffAttachments(previousAttachments, article.Attachments),
	}, nil
}

func (s *Service) RunReview(id string, channels []Channel, trigger string) (UpdateResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.articleIndex(id)
	if index < 0 {
		return UpdateResult{}, &ServiceError{Code: "article_not_found", Message: "文章不存在"}
	}
	article := &s.state.Articles[index]
	version, err := s.catalog.ActiveVersion(article.Type)
	if err != nil {
		return UpdateResult{}, err
	}
	if trigger == "" {
		trigger = "manual_review"
	}
	if err := validateChannels(channels); err != nil {
		return UpdateResult{}, err
	}
	selected := normalizeChannels(channels)
	run := s.reviewer.Review(article, version, selected, trigger)
	article.UpdatedAt = run.StartedAt
	s.state.Runs = append(s.state.Runs, run)
	if err := s.save(); err != nil {
		return UpdateResult{}, err
	}
	detail, err := s.detail(article.ID)
	if err != nil {
		return UpdateResult{}, err
	}
	return UpdateResult{
		Detail:          detail,
		ChangedChannels: selected,
		Run:             &run,
	}, nil
}

func (s *Service) IgnoreFinding(articleID, findingID, reason, actor string) (ArticleDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return ArticleDetail{}, &ServiceError{Code: "reason_required", Message: "人工忽略必须填写理由"}
	}
	if len([]rune(reason)) > 500 {
		return ArticleDetail{}, &ServiceError{Code: "reason_too_long", Message: "忽略理由不能超过 500 个字符"}
	}
	actor = strings.TrimSpace(actor)
	if actor == "" {
		actor = "内容编辑"
	}
	index := s.articleIndex(articleID)
	if index < 0 {
		return ArticleDetail{}, &ServiceError{Code: "article_not_found", Message: "文章不存在"}
	}
	article := &s.state.Articles[index]
	findingIndex := findingIndex(article.Findings, findingID)
	if findingIndex < 0 {
		return ArticleDetail{}, &ServiceError{Code: "finding_not_found", Message: "检查项不存在"}
	}
	finding := &article.Findings[findingIndex]
	if finding.Status == FindingResolved {
		return ArticleDetail{}, &ServiceError{Code: "finding_resolved", Message: "已解决的问题无需忽略"}
	}
	now := s.now().UTC()
	finding.Status = FindingIgnored
	finding.IgnoreReason = reason
	finding.IgnoredBy = actor
	finding.IgnoredAt = &now
	finding.ResolvedAt = nil
	s.state.Audits = append(s.state.Audits, AuditEntry{
		ID:        makeID("audit", fmt.Sprintf("%s|%s|%s", article.ID, finding.ID, now.Format(time.RFC3339Nano))),
		ArticleID: article.ID,
		FindingID: finding.ID,
		Action:    "ignored",
		Reason:    reason,
		Actor:     actor,
		CreatedAt: now,
	})
	s.recalculateArticleDecision(article)
	article.UpdatedAt = now
	if err := s.save(); err != nil {
		return ArticleDetail{}, err
	}
	return s.detail(article.ID)
}

func (s *Service) RestoreFinding(articleID, findingID, reason, actor string) (ArticleDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "撤销人工忽略"
	}
	actor = strings.TrimSpace(actor)
	if actor == "" {
		actor = "内容编辑"
	}
	index := s.articleIndex(articleID)
	if index < 0 {
		return ArticleDetail{}, &ServiceError{Code: "article_not_found", Message: "文章不存在"}
	}
	article := &s.state.Articles[index]
	findingIndex := findingIndex(article.Findings, findingID)
	if findingIndex < 0 {
		return ArticleDetail{}, &ServiceError{Code: "finding_not_found", Message: "检查项不存在"}
	}
	finding := &article.Findings[findingIndex]
	if finding.Status != FindingIgnored {
		return ArticleDetail{}, &ServiceError{Code: "finding_not_ignored", Message: "该检查项当前未被忽略"}
	}
	now := s.now().UTC()
	finding.Status = FindingOpen
	finding.IgnoreReason = ""
	finding.IgnoredBy = ""
	finding.IgnoredAt = nil
	finding.ResolvedAt = nil
	s.state.Audits = append(s.state.Audits, AuditEntry{
		ID:        makeID("audit", fmt.Sprintf("%s|%s|restore|%s", article.ID, finding.ID, now.Format(time.RFC3339Nano))),
		ArticleID: article.ID,
		FindingID: finding.ID,
		Action:    "restored",
		Reason:    reason,
		Actor:     actor,
		CreatedAt: now,
	})
	s.recalculateArticleDecision(article)
	article.UpdatedAt = now
	if err := s.save(); err != nil {
		return ArticleDetail{}, err
	}
	return s.detail(article.ID)
}
