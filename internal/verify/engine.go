package verify

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"citationdesk/internal/domain"
	"citationdesk/internal/matcher"
)

var citationPlaceholder = regexp.MustCompile(`\{\{([^}]+)\}\}`)

type Engine struct {
	Model domain.ModelInfo
}

type groupState struct {
	group domain.SourceGroup
	key   string
}

func NewEngine() *Engine {
	return &Engine{
		Model: domain.ModelInfo{
			Name:      "Evidence Matcher",
			Version:   "mock-evidence-v1",
			Mode:      "local mock",
			LatencyMS: 18,
		},
	}
}

func (e *Engine) Compute(workspace domain.Workspace) domain.Computed {
	groups, sourceToGroup := buildGroups(workspace.Sources)
	numbering := assignNumbers(workspace.Claims, sourceToGroup, groups)

	claimResults := make([]domain.ClaimResult, 0, len(workspace.Claims))
	for _, claim := range workspace.Claims {
		claimResults = append(claimResults, e.verifyClaim(claim, workspace.Sources, sourceToGroup, numbering))
	}

	backlinks := make(map[string][]domain.Backlink)
	for _, claim := range claimResults {
		seen := make(map[string]bool)
		for _, result := range claim.Citations {
			if result.GroupID == "" || seen[result.GroupID] {
				continue
			}
			seen[result.GroupID] = true
			backlinks[result.GroupID] = append(backlinks[result.GroupID], domain.Backlink{
				ClaimID: claim.ID,
				Order:   claim.Order,
				Section: claim.Section,
				Marker:  result.Marker,
			})
		}
	}

	groupResults := make([]domain.SourceGroup, 0, len(groups))
	for _, item := range groups {
		item.group.Number = numbering[item.group.ID]
		item.group.CitedBy = backlinks[item.group.ID]
		item.group.Uncited = item.group.Number == 0
		groupResults = append(groupResults, item.group)
	}
	sort.Slice(groupResults, func(i, j int) bool {
		left, right := groupResults[i], groupResults[j]
		if left.Uncited != right.Uncited {
			return !left.Uncited
		}
		if left.Number != right.Number && left.Number > 0 && right.Number > 0 {
			return left.Number < right.Number
		}
		return left.Primary.Title < right.Primary.Title
	})

	return domain.Computed{
		Report:        workspace.Report,
		Claims:        claimResults,
		SourceGroups:  groupResults,
		ManualEntries: workspace.ManualEntries,
		Activity:      workspace.Activity,
		Stats:         calculateStats(claimResults, workspace.ManualEntries),
		Model:         e.Model,
		GeneratedAt:   time.Now().UTC(),
	}
}

func (e *Engine) verifyClaim(
	claim domain.Claim,
	sources []domain.Source,
	sourceToGroup map[string]string,
	numbering map[string]int,
) domain.ClaimResult {
	result := domain.ClaimResult{
		ID:            claim.ID,
		Section:       claim.Section,
		SectionName:   claim.SectionName,
		Order:         claim.Order,
		Text:          claim.Text,
		Segments:      []domain.Segment{},
		Citations:     []domain.CitationResult{},
		ReviewReasons: []string{},
		Note:          claim.Note,
	}
	citationResults := make(map[string]domain.CitationResult, len(claim.Citations))
	seenGroups := make(map[string]bool)
	sourcesByID := make(map[string]domain.Source)
	for _, source := range sources {
		sourcesByID[source.ID] = source
	}

	for _, citation := range claim.Citations {
		source, exists := sourcesByID[citation.SourceID]
		groupID := sourceToGroup[citation.SourceID]
		citationResult := domain.CitationResult{
			CitationID:      citation.ID,
			SourceID:        citation.SourceID,
			GroupID:         groupID,
			Number:          numbering[groupID],
			CapturedVersion: citation.SourceVersion,
		}
		if !exists {
			citationResult.Status = "invalid"
			citationResult.Marker = "[?]"
			citationResult.Note = "来源记录不存在，引用已失效"
		} else {
			citationResult.SourceTitle = source.Title
			citationResult.Publisher = source.Publisher
			citationResult.SourceURL = source.URL
			citationResult.CurrentVersion = source.Version
			citationResult.SourceUpdated = citation.SourceVersion != "" && source.Version != "" &&
				citation.SourceVersion != source.Version
			alignment := matcher.Analyze(claim.Text, source.Content)
			citationResult.Relation = alignment.Relation
			citationResult.Score = alignment.Score
			citationResult.Evidence = alignment.Evidence
			citationResult.MatchedTerms = alignment.MatchedTerms
			citationResult.Marker = fmt.Sprintf("[%d]", citationResult.Number)
			if seenGroups[groupID] {
				citationResult.Duplicate = true
			}
			switch {
			case alignment.Relation == "conflict":
				citationResult.Status = "conflict"
				citationResult.Note = "原文与主张中的关键数值或表述冲突"
			case citationResult.SourceUpdated:
				citationResult.Status = "source_updated"
				citationResult.Note = "引用记录对应旧版本，来源已有更新"
			case citationResult.Duplicate:
				citationResult.Status = "duplicate"
				citationResult.Note = "同一来源组在本条主张中被重复引用"
			case alignment.Relation == "weak":
				citationResult.Status = "weak"
				citationResult.Note = "未找到足够明确的原文证据"
			default:
				citationResult.Status = "verified"
			}
			seenGroups[groupID] = true
		}
		citationResults[citation.ID] = citationResult
		result.Citations = append(result.Citations, citationResult)
	}

	result.Segments = buildSegments(claim.Text, citationResults)
	for _, segment := range result.Segments {
		if segment.Type == "citation" {
			result.RenderedText += segment.Marker
		} else {
			result.RenderedText += segment.Text
		}
	}
	supportGroups := make(map[string]bool)
	conflictGroups := make(map[string]bool)
	for _, citation := range result.Citations {
		switch {
		case citation.Status == "invalid":
			result.ReviewReasons = appendUnique(result.ReviewReasons, "invalid_citation")
		case citation.Status == "conflict":
			conflictGroups[citation.GroupID] = true
		case citation.Relation == "support":
			supportGroups[citation.GroupID] = true
		case citation.Relation == "weak":
			result.ReviewReasons = appendUnique(result.ReviewReasons, "weak_evidence")
		}
		if citation.SourceUpdated {
			result.ReviewReasons = appendUnique(result.ReviewReasons, "source_updated")
		}
		if citation.Duplicate {
			result.DuplicateCount++
			result.ReviewReasons = appendUnique(result.ReviewReasons, "duplicate_citation")
		}
	}
	result.SupportCount = len(supportGroups)
	result.ConflictCount = len(conflictGroups)
	result.SourceCount = countSourceGroups(result.Citations)
	result.Verdict, result.VerdictLabel, result.Explanation = classify(result)
	result.Confidence = confidence(result)
	return result
}

func buildSegments(text string, citations map[string]domain.CitationResult) []domain.Segment {
	matches := citationPlaceholder.FindAllStringSubmatchIndex(text, -1)
	segments := make([]domain.Segment, 0, len(matches)*2+1)
	cursor := 0
	for _, match := range matches {
		if match[0] > cursor {
			segments = append(segments, domain.Segment{Type: "text", Text: text[cursor:match[0]]})
		}
		id := text[match[2]:match[3]]
		if citation, ok := citations[id]; ok {
			segments = append(segments, domain.Segment{
				Type:       "citation",
				CitationID: citation.CitationID,
				Marker:     citation.Marker,
				Number:     citation.Number,
				Status:     citation.Status,
				Duplicate:  citation.Duplicate,
			})
		} else {
			segments = append(segments, domain.Segment{
				Type:       "citation",
				CitationID: id,
				Marker:     "[?]",
				Status:     "invalid",
			})
		}
		cursor = match[1]
	}
	if cursor < len(text) {
		segments = append(segments, domain.Segment{Type: "text", Text: text[cursor:]})
	}
	return segments
}

func buildGroups(sources []domain.Source) (map[string]groupState, map[string]string) {
	groups := make(map[string]groupState)
	sourceToGroup := make(map[string]string, len(sources))
	byKey := make(map[string][]domain.Source)
	for _, source := range sources {
		key := canonicalKey(source)
		byKey[key] = append(byKey[key], source)
	}
	for key, members := range byKey {
		sort.Slice(members, func(i, j int) bool {
			if members[i].UpdatedAt.Equal(members[j].UpdatedAt) {
				return members[i].ID < members[j].ID
			}
			return members[i].UpdatedAt.After(members[j].UpdatedAt)
		})
		primary := members[0]
		id := "grp-" + shortHash(key)
		aliases := make([]domain.SourceAlias, 0, len(members)-1)
		for _, source := range members {
			sourceToGroup[source.ID] = id
		}
		for _, source := range members[1:] {
			aliases = append(aliases, domain.SourceAlias{
				ID:          source.ID,
				Title:       source.Title,
				Publisher:   source.Publisher,
				URL:         source.URL,
				Version:     source.Version,
				UpdatedAt:   source.UpdatedAt,
				RetrievedAt: source.RetrievedAt,
			})
		}
		groups[id] = groupState{
			key: key,
			group: domain.SourceGroup{
				ID:             id,
				Primary:        primary,
				Aliases:        aliases,
				DuplicateCount: len(members) - 1,
			},
		}
	}
	return groups, sourceToGroup
}

func assignNumbers(claims []domain.Claim, sourceToGroup map[string]string, groups map[string]groupState) map[string]int {
	numbering := make(map[string]int, len(groups))
	next := 1
	for _, claim := range claims {
		for _, citation := range claim.Citations {
			groupID := sourceToGroup[citation.SourceID]
			if groupID == "" || numbering[groupID] > 0 {
				continue
			}
			numbering[groupID] = next
			next++
		}
	}
	return numbering
}

func classify(result domain.ClaimResult) (string, string, string) {
	if result.ConflictCount > 0 {
		return "conflict", "事实冲突", fmt.Sprintf(
			"%d 个来源对同一指标给出了不一致的数值，需回到原文确认口径。",
			result.ConflictCount,
		)
	}
	for _, reason := range result.ReviewReasons {
		if reason == "invalid_citation" {
			return "invalid", "引用失效", "存在无法定位的来源记录，引用标记已原样保留并转人工处理。"
		}
	}
	if result.SupportCount >= 2 {
		return "corroborated", "多源互证", fmt.Sprintf(
			"%d 个独立来源在原文中支持该主张，证据链完整。",
			result.SupportCount,
		)
	}
	if result.SupportCount == 1 {
		explanation := "仅 1 个独立来源支持该主张，建议补充第二来源。"
		if contains(result.ReviewReasons, "source_updated") {
			explanation = "来源已有新版本，当前引用仍对应旧版本；建议核对修订数据。"
		}
		return "single_source", "单一来源", explanation
	}
	return "unverified", "待核实", "未找到可支撑该主张的明确原文，需人工复核。"
}

func confidence(result domain.ClaimResult) float64 {
	if len(result.Citations) == 0 {
		return 0
	}
	total := 0.0
	usable := 0
	for _, citation := range result.Citations {
		if citation.Status == "invalid" {
			continue
		}
		total += citation.Score
		usable++
	}
	if usable == 0 {
		return 0
	}
	value := total / float64(usable)
	if result.ConflictCount > 0 {
		value *= 0.55
	}
	return math.Round(value*100) / 100
}

func calculateStats(claims []domain.ClaimResult, manual []domain.ManualEntry) domain.Stats {
	stats := domain.Stats{Claims: len(claims), ManualEntries: len(manual)}
	for _, claim := range claims {
		switch claim.Verdict {
		case "corroborated":
			stats.Corroborated++
		case "single_source":
			stats.SingleSource++
		case "conflict":
			stats.Conflicts++
		}
		if len(claim.ReviewReasons) > 0 {
			stats.NeedsReview++
		}
		for _, reason := range claim.ReviewReasons {
			switch reason {
			case "invalid_citation":
				stats.InvalidCitations++
			case "source_updated":
				stats.StaleSources++
			case "duplicate_citation":
				stats.DuplicateCitations++
			}
		}
	}
	for _, entry := range manual {
		if !entry.Resolved {
			stats.UnresolvedManual++
		}
	}
	return stats
}

func canonicalKey(source domain.Source) string {
	if key := strings.ToLower(strings.TrimSpace(source.GroupKey)); key != "" {
		return key
	}
	parsed, err := url.Parse(strings.TrimSpace(source.URL))
	if err == nil && parsed.Host != "" {
		host := strings.ToLower(strings.TrimPrefix(parsed.Host, "www."))
		path := strings.TrimRight(parsed.EscapedPath(), "/")
		return host + path
	}
	return strings.ToLower(strings.TrimSpace(source.Title))
}

func shortHash(value string) string {
	sum := sha1.Sum([]byte(value))
	return hex.EncodeToString(sum[:])[:10]
}

func countSourceGroups(citations []domain.CitationResult) int {
	seen := make(map[string]bool)
	for _, citation := range citations {
		if citation.GroupID != "" {
			seen[citation.GroupID] = true
		}
	}
	return len(seen)
}

func appendUnique(values []string, value string) []string {
	if contains(values, value) {
		return values
	}
	return append(values, value)
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
