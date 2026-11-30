package conflict

import (
	"fmt"
	"strings"
	"time"
)

func (s *Service) Check() (CheckResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := s.checkLocked(s.clock().UTC())
	if result.Created > 0 || result.Updated > 0 {
		if err := s.store.Save(s.state); err != nil {
			return CheckResult{}, err
		}
	}
	return result, nil
}

func (s *Service) checkLocked(now time.Time) CheckResult {
	documents := make(map[string]Document, len(s.state.Documents))
	for _, document := range s.state.Documents {
		documents[document.ID] = document
	}

	result := CheckResult{CheckedAt: nowRFC3339(now)}
	candidates := s.matcher.Scan(s.state.Documents)
	result.Pairs = len(candidates)

	existing := make(map[string]bool, len(s.state.Conflicts))
	for index := range s.state.Conflicts {
		conflict := &s.state.Conflicts[index]
		existing[conflict.PairKey] = true
		leftDocument, leftOK := documents[conflict.Left.DocumentID]
		rightDocument, rightOK := documents[conflict.Right.DocumentID]
		if !leftOK || !rightOK {
			continue
		}
		leftChanged := claimChanged(conflict.Left, leftDocument)
		rightChanged := claimChanged(conflict.Right, rightDocument)
		if !leftChanged && !rightChanged {
			continue
		}

		oldStatus := conflict.Status
		details := claimChangeDetails(conflict.Left, leftDocument, conflict.Right, rightDocument)
		conflict.Left = claimFromDocument(leftDocument)
		conflict.Right = claimFromDocument(rightDocument)
		conflict.QueuePriority = max(conflict.Left.Authority, conflict.Right.Authority)
		conflict.UpdatedAt = nowRFC3339(now)

		action, label := "source_updated", "来源资料已更新"
		if oldStatus == StatusConfirmed || oldStatus == StatusMerged || oldStatus == StatusFalsePositive {
			conflict.Status = StatusReopened
			action, label = "reopened", "来源版本更新，结论重新打开"
			result.Reopened++
		}
		conflict.History = append(conflict.History, HistoryEvent{
			ID: newID("ev", now), At: nowRFC3339(now), Actor: "系统",
			Action: action, Label: label, Detail: details,
			Note:       "旧结论与双方历史快照仍保留；请基于最新来源重新处理。",
			FromStatus: oldStatus, ToStatus: conflict.Status,
		})
		result.Updated++
	}

	for _, candidate := range candidates {
		pairKey := makePairKey(candidate.LeftDocID, candidate.RightDocID, candidate.Topic)
		if existing[pairKey] {
			continue
		}
		left, leftOK := documents[candidate.LeftDocID]
		right, rightOK := documents[candidate.RightDocID]
		if !leftOK || !rightOK {
			continue
		}
		conflict := newDetectedConflict(candidate, left, right, now)
		s.state.Conflicts = append(s.state.Conflicts, conflict)
		existing[pairKey] = true
		result.Created++
	}

	s.checkedAt = result.CheckedAt
	return result
}

func newDetectedConflict(candidate Candidate, left, right Document, now time.Time) Conflict {
	return Conflict{
		ID:            newID("cf", now),
		PairKey:       makePairKey(left.ID, right.ID, candidate.Topic),
		Topic:         candidate.Topic,
		Status:        StatusPending,
		QueuePriority: max(left.Authority, right.Authority),
		Confidence:    candidate.Confidence,
		ModelReason:   candidate.Reason,
		Left:          claimFromDocument(left),
		Right:         claimFromDocument(right),
		OpenedAt:      nowRFC3339(now),
		UpdatedAt:     nowRFC3339(now),
		History: []HistoryEvent{{
			ID: newID("ev", now), At: nowRFC3339(now), Actor: "系统",
			Action: "detected", Label: "系统检测到主题候选",
			Detail:   "保留双方原文、来源版本、时间与权威度，等待人工复核。",
			ToStatus: StatusPending,
		}},
	}
}

func claimChanged(previous Claim, document Document) bool {
	return previous.Version != document.CurrentVersion ||
		previous.UpdatedAt != document.UpdatedAt ||
		previous.Text != document.Text ||
		previous.Topic != document.Topic ||
		previous.Source != document.Source ||
		previous.Authority != document.Authority
}

func claimChangeDetails(left Claim, leftDocument Document, right Claim, rightDocument Document) string {
	parts := make([]string, 0, 2)
	if left.Version != leftDocument.CurrentVersion {
		parts = append(parts, fmt.Sprintf("左侧「%s」v%d → v%d", left.Source, left.Version, leftDocument.CurrentVersion))
	}
	if right.Version != rightDocument.CurrentVersion {
		parts = append(parts, fmt.Sprintf("右侧「%s」v%d → v%d", right.Source, right.Version, rightDocument.CurrentVersion))
	}
	if len(parts) == 0 {
		parts = append(parts, "来源内容或权威度发生变化，双方快照已刷新")
	}
	return strings.Join(parts, "；") + "。"
}

func max(left, right int) int {
	if left > right {
		return left
	}
	return right
}
