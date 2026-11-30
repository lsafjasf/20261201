package contentreview

import (
	"fmt"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"
)

func (s *Service) articleIndex(id string) int {
	for index := range s.state.Articles {
		if s.state.Articles[index].ID == id {
			return index
		}
	}
	return -1
}

func (s *Service) detail(id string) (ArticleDetail, error) {
	index := s.articleIndex(id)
	if index < 0 {
		return ArticleDetail{}, &ServiceError{Code: "article_not_found", Message: "文章不存在"}
	}
	article := cloneArticle(s.state.Articles[index])
	version, err := s.catalog.ActiveVersion(article.Type)
	if err != nil {
		return ArticleDetail{}, err
	}
	var runs []ReviewRun
	var latest *ReviewRun
	for index := len(s.state.Runs) - 1; index >= 0; index-- {
		run := s.state.Runs[index]
		if run.ArticleID != article.ID {
			continue
		}
		copied := cloneRun(run)
		if latest == nil {
			latest = &copied
		}
		if len(runs) < 16 {
			runs = append(runs, copied)
		}
	}
	if article.LatestRunID != "" {
		for index := range runs {
			if runs[index].ID == article.LatestRunID {
				latest = &runs[index]
				break
			}
		}
	}
	var audits []AuditEntry
	for index := len(s.state.Audits) - 1; index >= 0; index-- {
		entry := s.state.Audits[index]
		if entry.ArticleID != article.ID {
			continue
		}
		if len(audits) < 20 {
			audits = append(audits, entry)
		}
	}
	return ArticleDetail{
		Article:     article,
		RuleVersion: *version,
		TypeLabel:   version.TypeLabel,
		Stats:       CalculateStats(article.Findings, len(article.Conflicts)),
		LatestRun:   latest,
		Runs:        runs,
		Audits:      audits,
	}, nil
}

func cloneArticle(article Article) Article {
	cloned := article
	cloned.Attachments = append([]Attachment(nil), article.Attachments...)
	cloned.Findings = append([]Finding(nil), article.Findings...)
	cloned.Conflicts = append([]Conflict(nil), article.Conflicts...)
	for index := range cloned.Conflicts {
		cloned.Conflicts[index].RuleIDs = append([]string(nil), article.Conflicts[index].RuleIDs...)
		cloned.Conflicts[index].FindingIDs = append([]string(nil), article.Conflicts[index].FindingIDs...)
	}
	return cloned
}

func cloneRun(run ReviewRun) ReviewRun {
	cloned := run
	cloned.Channels = append([]Channel(nil), run.Channels...)
	cloned.EvaluatedRuleIDs = append([]string(nil), run.EvaluatedRuleIDs...)
	cloned.Conflicts = append([]Conflict(nil), run.Conflicts...)
	for index := range cloned.Conflicts {
		cloned.Conflicts[index].RuleIDs = append([]string(nil), run.Conflicts[index].RuleIDs...)
		cloned.Conflicts[index].FindingIDs = append([]string(nil), run.Conflicts[index].FindingIDs...)
	}
	return cloned
}

func (s *Service) validateArticleInput(input *ArticleInput) error {
	input.Title = strings.TrimSpace(input.Title)
	input.Type = strings.TrimSpace(input.Type)
	if input.Title == "" {
		return &ServiceError{Code: "title_required", Message: "文章标题不能为空"}
	}
	if len([]rune(input.Title)) > 120 {
		return &ServiceError{Code: "title_too_long", Message: "文章标题不能超过 120 个字符"}
	}
	if _, err := s.catalog.ActiveVersion(input.Type); err != nil {
		return &ServiceError{Code: "unknown_article_type", Message: fmt.Sprintf("不支持的文章类型: %s", input.Type)}
	}
	if len(input.Attachments) > 20 {
		return &ServiceError{Code: "too_many_attachments", Message: "单篇文章最多支持 20 个附件"}
	}
	return nil
}

func normalizeAttachments(attachments []Attachment, now time.Time) []Attachment {
	if attachments == nil {
		return []Attachment{}
	}
	result := make([]Attachment, 0, len(attachments))
	for index, attachment := range attachments {
		attachment.Name = strings.TrimSpace(attachment.Name)
		attachment.URL = strings.TrimSpace(attachment.URL)
		if attachment.Name == "" {
			attachment.Name = fmt.Sprintf("附件 %d", index+1)
		}
		if attachment.ID == "" {
			attachment.ID = makeID("att", fmt.Sprintf("%s|%d|%s", attachment.Name, index, now.Format(time.RFC3339Nano)))
		}
		attachment.Extension = strings.ToLower(strings.TrimPrefix(attachment.Extension, "."))
		if attachment.Extension == "" {
			attachment.Extension = strings.TrimPrefix(strings.ToLower(filepath.Ext(attachment.Name)), ".")
		}
		if attachment.SizeKB < 0 {
			attachment.SizeKB = 0
		}
		result = append(result, attachment)
	}
	return result
}

func sameAttachments(left, right []Attachment) bool {
	return reflect.DeepEqual(left, right)
}

func diffAttachments(before, after []Attachment) map[string][]string {
	beforeByID := map[string]Attachment{}
	afterByID := map[string]Attachment{}
	for _, attachment := range before {
		beforeByID[attachment.ID] = attachment
	}
	for _, attachment := range after {
		afterByID[attachment.ID] = attachment
	}
	diff := map[string][]string{}
	for id, attachment := range afterByID {
		if previous, ok := beforeByID[id]; !ok {
			diff["added"] = append(diff["added"], attachment.Name)
		} else if !reflect.DeepEqual(previous, attachment) {
			diff["updated"] = append(diff["updated"], attachment.Name)
		}
	}
	for id, attachment := range beforeByID {
		if _, ok := afterByID[id]; !ok {
			diff["removed"] = append(diff["removed"], attachment.Name)
		}
	}
	for key := range diff {
		sort.Strings(diff[key])
	}
	return diff
}

func (s *Service) recalculateArticleDecision(article *Article) {
	article.Conflicts = calculateConflicts(article.Findings)
	for index := range article.Findings {
		article.Findings[index].ConflictWinner = false
	}
	for _, conflict := range article.Conflicts {
		if index := findingIndex(article.Findings, conflict.WinnerFindingID); index >= 0 {
			article.Findings[index].ConflictWinner = true
		}
	}
}

func (s *Service) seed(path string) error {
	seeds, err := loadSeedArticles(path)
	if err != nil || len(seeds) == 0 {
		return err
	}
	now := s.now().UTC()
	for index := range seeds {
		seed := seeds[index]
		input := ArticleInput{
			Title:       seed.Title,
			Type:        seed.Type,
			Body:        seed.Body,
			Attachments: seed.Attachments,
		}
		if normalizeSeedInput(&input); input.Title == "" {
			continue
		}
		if _, err := s.catalog.ActiveVersion(input.Type); err != nil {
			continue
		}
		article := Article{
			ID:          seed.ID,
			Title:       strings.TrimSpace(input.Title),
			Type:        input.Type,
			Body:        input.Body,
			Attachments: normalizeAttachments(input.Attachments, now),
			Findings:    []Finding{},
			Conflicts:   []Conflict{},
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if article.ID == "" {
			article.ID = makeID("art", fmt.Sprintf("%s|%d|%s", input.Title, index, now.Format(time.RFC3339Nano)))
		}
		version, _ := s.catalog.ActiveVersion(article.Type)
		run := s.reviewer.Review(&article, version, nil, "initial")
		s.state.Articles = append(s.state.Articles, article)
		s.state.Runs = append(s.state.Runs, run)
	}
	return s.save()
}

func normalizeSeedInput(input *ArticleInput) {
	input.Title = strings.TrimSpace(input.Title)
	input.Type = strings.TrimSpace(input.Type)
	input.Attachments = normalizeAttachments(input.Attachments, time.Now().UTC())
}

func (s *Service) save() error {
	return s.store.Save(s.state)
}
