package main

import (
	"errors"
	"sort"
	"strings"
	"time"
)

func (s *Store) Report(periodKey, roleKey string, now time.Time) (Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	report, err := s.buildReportLocked(periodKey, roleKey, now)
	if err != nil {
		return Report{}, err
	}
	if err := s.autoArchiveLocked(report); err != nil {
		return Report{}, err
	}
	report.History = s.historyLocked(roleKey, 8)
	return report, nil
}

func (s *Store) buildReportLocked(periodKey, roleKey string, now time.Time) (Report, error) {
	period := periodByKey(periodKey)
	role := roleByKey(roleKey)
	end := now
	start := now.Add(-time.Duration(period.Days) * 24 * time.Hour)
	previousEnd := start
	previousStart := previousEnd.Add(-time.Duration(period.Days) * 24 * time.Hour)

	report := Report{
		Period: period, Role: role, Start: start, End: end, GeneratedAt: now,
		Model: modelInfoPtr(s.model.Info()), AllTimeUnique: len(s.data.Topics),
		DedupNote: "跨租户、部门、会话与时间归并同一主题，报告内只计 1 个缺口",
	}
	views, totals := s.aggregateLocked(start, end, role, period.Days)
	report.Topics = views
	report.Totals = totals
	_, report.Previous = s.aggregateLocked(previousStart, previousEnd, role, period.Days)
	return report, nil
}

func modelInfoPtr(info ModelInfo) *ModelInfo {
	return &info
}

func (s *Store) aggregateLocked(start, end time.Time, role RoleDef, days int) ([]TopicView, Totals) {
	grouped := make(map[string][]Evidence)
	totals := Totals{}
	sessions := make(map[string]struct{})
	tenants := make(map[string]struct{})
	departments := make(map[string]struct{})
	variants := make(map[string]struct{})
	reopened := make(map[string]struct{})
	active, ignored := 0, 0

	for _, evidence := range s.data.Evidence {
		if !within(evidence.AskedAt, start, end) || !departmentAllowed(evidence.Department, role) {
			continue
		}
		grouped[evidence.TopicID] = append(grouped[evidence.TopicID], evidence)
		totals.EvidenceCount++
		sessions[evidence.Tenant+"|"+evidence.Session] = struct{}{}
		tenants[evidence.Tenant] = struct{}{}
		departments[evidence.Department] = struct{}{}
		variants[normalizeQuestion(evidence.Question)] = struct{}{}
	}

	startDay := dayStart(start)
	dayCount := int(dayStart(end).Sub(startDay).Hours()/24) + 1
	if dayCount < days {
		dayCount = days
	}
	views := make([]TopicView, 0, len(grouped))
	for topicID, evidenceList := range grouped {
		topic, ok := s.topicByIDLocked(topicID)
		if !ok {
			continue
		}
		sort.Slice(evidenceList, func(i, j int) bool { return evidenceList[i].AskedAt.Before(evidenceList[j].AskedAt) })
		view := s.buildTopicView(topic, evidenceList, startDay, dayCount)
		view.TotalEvidenceCount = s.totalEvidenceCountLocked(topicID)
		if topic.Status == statusIgnored {
			ignored++
		} else {
			active++
		}
		if !topic.CreatedAt.Before(start) && !topic.CreatedAt.After(end) {
			totals.NewCount++
		}
		if topic.ReopenedAt != nil && !topic.ReopenedAt.Before(start) && !topic.ReopenedAt.After(end) {
			reopened[topicID] = struct{}{}
		}
		views = append(views, view)
	}
	sort.Slice(views, func(i, j int) bool {
		if views[i].EvidenceCount != views[j].EvidenceCount {
			return views[i].EvidenceCount > views[j].EvidenceCount
		}
		return views[i].LastSeen.After(views[j].LastSeen)
	})
	totals.UniqueCount = len(views)
	totals.ActiveCount = active
	totals.IgnoredCount = ignored
	totals.SessionCount = len(sessions)
	totals.VariantCount = len(variants)
	totals.TenantCount = len(tenants)
	totals.DepartmentCount = len(departments)
	totals.ReopenedCount = len(reopened)
	return views, totals
}

func (s *Store) buildTopicView(topic Topic, evidenceList []Evidence, startDay time.Time, dayCount int) TopicView {
	sources := make(map[string]*SourceSummary)
	variants := make(map[string]string)
	sessions := make(map[string]struct{})
	tenants := make(map[string]struct{})
	departments := make(map[string]struct{})
	daily := make([]int, dayCount)

	for _, evidence := range evidenceList {
		key := evidence.Tenant + "|" + evidence.Department + "|" + evidence.Channel
		source, ok := sources[key]
		if !ok {
			source = &SourceSummary{
				Tenant: evidence.Tenant, Department: evidence.Department, Channel: evidence.Channel,
			}
			sources[key] = source
		}
		source.Count++
		source.SessionCount++
		source.LastSeen = evidence.AskedAt.Format("01-02 15:04")
		sessions[evidence.Session] = struct{}{}
		tenants[evidence.Tenant] = struct{}{}
		departments[evidence.Department] = struct{}{}
		variantKey := normalizeQuestion(evidence.Question)
		if _, exists := variants[variantKey]; !exists {
			variants[variantKey] = evidence.Question
		}
		day := int(dayStart(evidence.AskedAt).Sub(startDay).Hours() / 24)
		if day >= 0 && day < len(daily) {
			daily[day]++
		}
	}

	events := make([]TopicEvent, 0)
	for _, event := range s.data.Events {
		if event.TopicID == topic.ID {
			events = append(events, event)
		}
	}
	sort.Slice(events, func(i, j int) bool { return events[i].At.After(events[j].At) })
	if len(events) > 12 {
		events = events[:12]
	}

	sourceList := make([]SourceSummary, 0, len(sources))
	for _, source := range sources {
		sourceList = append(sourceList, *source)
	}
	sort.Slice(sourceList, func(i, j int) bool {
		if sourceList[i].Count != sourceList[j].Count {
			return sourceList[i].Count > sourceList[j].Count
		}
		return sourceList[i].Tenant < sourceList[j].Tenant
	})
	variantList := make([]string, 0, len(variants))
	for _, question := range variants {
		variantList = append(variantList, question)
	}
	sort.Slice(variantList, func(i, j int) bool {
		return len([]rune(variantList[i])) < len([]rune(variantList[j]))
	})
	if len(variantList) > 8 {
		variantList = variantList[:8]
	}

	return TopicView{
		ID: topic.ID, RepresentativeQuestion: topic.RepresentativeQuestion,
		CanonicalIntent: topic.CanonicalIntent, Signature: topic.Signature, Status: topic.Status,
		EvidenceCount: len(evidenceList), SessionCount: len(sessions),
		VariantCount: len(variants), TenantCount: len(tenants), DepartmentCount: len(departments),
		FirstSeen: evidenceList[0].AskedAt, LastSeen: evidenceList[len(evidenceList)-1].AskedAt,
		DailyCounts: daily, Sources: sourceList, Variants: variantList,
		ReopenCount: topic.ReopenCount, ReopenedAt: topic.ReopenedAt, Events: events,
		IsNew: topic.CreatedAt.After(startDay),
	}
}

func (s *Store) totalEvidenceCountLocked(topicID string) int {
	count := 0
	for _, evidence := range s.data.Evidence {
		if evidence.TopicID == topicID {
			count++
		}
	}
	return count
}

func (s *Store) historyLocked(roleKey string, limit int) []Snapshot {
	result := make([]Snapshot, 0)
	for i := len(s.data.Snapshots) - 1; i >= 0; i-- {
		snapshot := s.data.Snapshots[i]
		if snapshot.Role != roleKey {
			continue
		}
		result = append(result, snapshot)
		if limit > 0 && len(result) >= limit {
			break
		}
	}
	return result
}

func (s *Store) History(roleKey string) []Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.historyLocked(roleKey, 0)
}

func (s *Store) Snapshot(id string) (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, snapshot := range s.data.Snapshots {
		if snapshot.ID == id {
			return snapshot, nil
		}
	}
	return Snapshot{}, errors.New("快照不存在")
}

func within(value, start, end time.Time) bool {
	return !value.Before(start) && !value.After(end)
}

func departmentAllowed(department string, role RoleDef) bool {
	if len(role.Departments) == 0 {
		return true
	}
	for _, allowed := range role.Departments {
		if department == allowed {
			return true
		}
	}
	return false
}

func dayStart(t time.Time) time.Time {
	year, month, day := t.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, t.Location())
}

func sortedSetKeys(items map[string]struct{}) []string {
	keys := make([]string, 0, len(items))
	for key := range items {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func scopeLabel(role RoleDef) string {
	if len(role.Departments) == 0 {
		return "全部部门"
	}
	return strings.Join(role.Departments, " · ")
}
