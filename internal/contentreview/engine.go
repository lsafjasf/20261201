package contentreview

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"
)

type Reviewer struct {
	catalog  *Catalog
	model    *MockModel
	now      func() time.Time
	sequence uint64
}

func NewReviewer(catalog *Catalog) *Reviewer {
	return &Reviewer{
		catalog: catalog,
		model:   NewMockModel(catalog.Model),
		now:     time.Now,
	}
}

func (r *Reviewer) SetClock(now func() time.Time) {
	r.now = now
}

func (r *Reviewer) Review(article *Article, version *RuleVersion, channels []Channel, trigger string) ReviewRun {
	started := r.now().UTC()
	r.sequence++
	selected := normalizeChannels(channels)
	evaluated := map[string]bool{}
	triggered := map[string]bool{}
	preserved := 0
	for _, finding := range article.Findings {
		if (finding.Status == FindingOpen || finding.Status == FindingIgnored) && !channelSelected(selected, finding.Channel) {
			preserved++
		}
	}

	run := ReviewRun{
		ID:            makeID("run", fmt.Sprintf("%s|%s|%d|%d", article.ID, started.Format(time.RFC3339Nano), len(article.Findings), r.sequence)),
		ArticleID:     article.ID,
		RuleVersionID: version.ID,
		Trigger:       trigger,
		Channels:      selected,
		Preserved:     preserved,
		StartedAt:     started,
	}

	now := started
	for _, rule := range version.Rules {
		if !channelSelected(selected, rule.Channel) {
			continue
		}
		evaluated[rule.ID] = true
		run.EvaluatedRuleIDs = append(run.EvaluatedRuleIDs, rule.ID)
		hits := evaluateRule(article, rule, r.model)
		for _, hit := range hits {
			id := findingID(rule.ID, hit.TargetKey)
			triggered[id] = true
			index := findingIndex(article.Findings, id)
			if index >= 0 {
				finding := &article.Findings[index]
				before := finding.Status
				applyTriggeredFinding(finding, version, rule, hit, now)
				if before == FindingResolved {
					run.Reopened++
					finding.ReopenCount++
				}
				run.Persisting++
				continue
			}
			finding := newFinding(article.ID, version, rule, hit, now)
			article.Findings = append(article.Findings, finding)
			run.NewFindings++
		}
	}

	for index := range article.Findings {
		finding := &article.Findings[index]
		if !channelSelected(selected, finding.Channel) {
			continue
		}
		if triggered[finding.ID] {
			continue
		}
		if !evaluated[finding.RuleID] {
			if finding.Status != FindingResolved {
				markResolved(finding, now)
				run.ResolvedNow++
			}
			continue
		}
		finding.EvaluatedAt = now
		if finding.Status != FindingResolved {
			markResolved(finding, now)
			run.ResolvedNow++
		}
	}

	article.Conflicts = calculateConflicts(article.Findings)
	for index := range article.Findings {
		article.Findings[index].ConflictWinner = false
	}
	for _, conflict := range article.Conflicts {
		if index := findingIndex(article.Findings, conflict.WinnerFindingID); index >= 0 {
			article.Findings[index].ConflictWinner = true
		}
	}
	run.Conflicts = article.Conflicts
	run.Stats = CalculateStats(article.Findings, len(article.Conflicts))
	run.FinishedAt = r.now().UTC()
	article.LastReviewed = run.StartedAt
	article.LatestRunID = run.ID
	sortFindings(article.Findings)
	return run
}

func newFinding(articleID string, version *RuleVersion, rule Rule, hit ruleHit, now time.Time) Finding {
	return Finding{
		ID:            findingID(rule.ID, hit.TargetKey),
		RuleID:        rule.ID,
		RuleVersionID: version.ID,
		RuleName:      rule.Name,
		Severity:      rule.Severity,
		Status:        FindingOpen,
		Channel:       rule.Channel,
		Scope:         hit.Scope,
		AttachmentID:  hit.AttachmentID,
		Message:       hit.Message,
		Detail:        hit.Detail,
		Priority:      rule.Priority,
		ConflictGroup: rule.ConflictGroup,
		ConflictNote:  rule.ConflictNote,
		FirstSeenAt:   now,
		LastSeenAt:    now,
		EvaluatedAt:   now,
	}
}

func applyTriggeredFinding(finding *Finding, version *RuleVersion, rule Rule, hit ruleHit, now time.Time) {
	if finding.Status == FindingResolved {
		finding.Status = FindingOpen
		finding.ResolvedAt = nil
	} else if finding.Status != FindingIgnored {
		finding.Status = FindingOpen
	}
	finding.RuleID = rule.ID
	finding.RuleVersionID = version.ID
	finding.RuleName = rule.Name
	finding.Severity = rule.Severity
	finding.Channel = rule.Channel
	finding.Scope = hit.Scope
	finding.AttachmentID = hit.AttachmentID
	finding.Message = hit.Message
	finding.Detail = hit.Detail
	finding.Priority = rule.Priority
	finding.ConflictGroup = rule.ConflictGroup
	finding.ConflictNote = rule.ConflictNote
	finding.LastSeenAt = now
	finding.EvaluatedAt = now
}

func markResolved(finding *Finding, now time.Time) {
	if finding.Status != FindingResolved {
		when := now
		finding.ResolvedAt = &when
	}
	finding.Status = FindingResolved
	finding.ConflictWinner = false
}

func findingIndex(findings []Finding, id string) int {
	for index := range findings {
		if findings[index].ID == id {
			return index
		}
	}
	return -1
}

func findingID(ruleID, targetKey string) string {
	sum := sha256.Sum256([]byte(ruleID + "|" + targetKey))
	return "f_" + hex.EncodeToString(sum[:8])
}

func makeID(prefix, seed string) string {
	sum := sha256.Sum256([]byte(seed))
	return prefix + "_" + hex.EncodeToString(sum[:8])
}

func normalizeChannels(channels []Channel) []Channel {
	if len(channels) == 0 {
		return []Channel{ChannelContent, ChannelAttachments}
	}
	seen := map[Channel]bool{}
	result := make([]Channel, 0, 2)
	for _, channel := range channels {
		if channel != ChannelContent && channel != ChannelAttachments {
			continue
		}
		if seen[channel] {
			continue
		}
		seen[channel] = true
		result = append(result, channel)
	}
	if len(result) == 0 {
		return []Channel{ChannelContent, ChannelAttachments}
	}
	return result
}

func validateChannels(channels []Channel) error {
	for _, channel := range channels {
		if channel != ChannelContent && channel != ChannelAttachments {
			return &ServiceError{Code: "invalid_channel", Message: fmt.Sprintf("无效的检查通道: %s", channel)}
		}
	}
	return nil
}

func channelSelected(selected []Channel, channel Channel) bool {
	for _, candidate := range selected {
		if candidate == channel {
			return true
		}
	}
	return false
}

func sortFindings(findings []Finding) {
	statusRank := func(status FindingStatus) int {
		switch status {
		case FindingOpen:
			return 0
		case FindingIgnored:
			return 1
		default:
			return 2
		}
	}
	sort.SliceStable(findings, func(left, right int) bool {
		a, b := findings[left], findings[right]
		if statusRank(a.Status) != statusRank(b.Status) {
			return statusRank(a.Status) < statusRank(b.Status)
		}
		if a.Severity != b.Severity {
			return a.Severity == SeverityBlocking
		}
		if a.Priority != b.Priority {
			return a.Priority > b.Priority
		}
		return a.RuleName < b.RuleName
	})
}

func CalculateStats(findings []Finding, conflicts int) ReviewStats {
	stats := ReviewStats{Total: len(findings), Conflicts: conflicts}
	for _, finding := range findings {
		switch finding.Status {
		case FindingResolved:
			stats.Resolved++
		case FindingIgnored:
			stats.Ignored++
		case FindingOpen:
			if finding.Severity == SeverityBlocking {
				stats.BlockingOpen++
			} else {
				stats.AdvisoryOpen++
			}
		}
	}
	switch {
	case stats.BlockingOpen > 0 && stats.Ignored > 0:
		stats.Decision = "blocked"
		stats.DecisionLabel = "暂不可发布"
		stats.DecisionNote = fmt.Sprintf("仍有 %d 个未处理阻断问题；已忽略项不计入未处理数量。", countUnignoredBlocking(findings))
	case stats.BlockingOpen > 0:
		stats.Decision = "blocked"
		stats.DecisionLabel = "暂不可发布"
		stats.DecisionNote = fmt.Sprintf("有 %d 个阻断问题需要修复，或记录理由后人工忽略。", stats.BlockingOpen)
	case stats.Conflicts > 0:
		stats.Decision = "conflict"
		stats.DecisionLabel = "待确认冲突"
		stats.DecisionNote = "规则存在冲突，系统已按优先级给出处理建议。"
	case stats.Ignored > 0:
		stats.Decision = "waived"
		stats.DecisionLabel = "可带记录发布"
		stats.DecisionNote = fmt.Sprintf("%d 个问题已人工忽略，忽略理由已写入审计记录。", stats.Ignored)
	case stats.AdvisoryOpen > 0:
		stats.Decision = "advisory"
		stats.DecisionLabel = "可发布，有关注项"
		stats.DecisionNote = fmt.Sprintf("没有阻断问题，仍有 %d 条建议可优化。", stats.AdvisoryOpen)
	default:
		stats.Decision = "ready"
		stats.DecisionLabel = "检查通过"
		stats.DecisionNote = "当前规则版本下没有待处理问题。"
	}
	return stats
}

func countUnignoredBlocking(findings []Finding) int {
	count := 0
	for _, finding := range findings {
		if finding.Severity == SeverityBlocking && finding.Status == FindingOpen {
			count++
		}
	}
	return count
}

func calculateConflicts(findings []Finding) []Conflict {
	groups := map[string][]Finding{}
	for _, finding := range findings {
		finding.ConflictWinner = false
		if finding.Status != FindingOpen || finding.ConflictGroup == "" {
			continue
		}
		groups[finding.ConflictGroup] = append(groups[finding.ConflictGroup], finding)
	}
	var conflicts []Conflict
	for group, members := range groups {
		if len(members) < 2 {
			continue
		}
		sort.SliceStable(members, func(left, right int) bool {
			if members[left].Priority != members[right].Priority {
				return members[left].Priority > members[right].Priority
			}
			if members[left].Severity != members[right].Severity {
				return members[left].Severity == SeverityBlocking
			}
			return members[left].RuleID < members[right].RuleID
		})
		winner := members[0]
		conflict := Conflict{
			Group:           group,
			Title:           "规则冲突：" + winner.ConflictNote,
			WinnerRuleID:    winner.RuleID,
			WinnerFindingID: winner.ID,
			WinnerPriority:  winner.Priority,
			Summary:         fmt.Sprintf("“%s”（优先级 %d）优先于其他 %d 条冲突建议。", winner.RuleName, winner.Priority, len(members)-1),
		}
		seeds := make([]string, 0, len(members))
		for index := range members {
			members[index].ConflictWinner = index == 0
			conflict.RuleIDs = append(conflict.RuleIDs, members[index].RuleID)
			conflict.FindingIDs = append(conflict.FindingIDs, members[index].ID)
			seeds = append(seeds, members[index].ID)
		}
		sort.Strings(seeds)
		conflict.ID = "conflict_" + strings.TrimPrefix(makeID("h", group+"|"+strings.Join(seeds, "|")), "h_")
		conflicts = append(conflicts, conflict)
	}
	sort.SliceStable(conflicts, func(left, right int) bool {
		if conflicts[left].WinnerPriority != conflicts[right].WinnerPriority {
			return conflicts[left].WinnerPriority > conflicts[right].WinnerPriority
		}
		return conflicts[left].Group < conflicts[right].Group
	})
	return conflicts
}
