package api

import (
	"fmt"
	"net/http"
	"sort"

	"churnlens/internal/domain"
)

type reasonRef struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

type scoreChange struct {
	Code      string `json:"code"`
	Label     string `json:"label"`
	FromRank  int    `json:"fromRank"`
	ToRank    int    `json:"toRank"`
	FromScore int    `json:"fromScore"`
	ToScore   int    `json:"toScore"`
}

type evidenceChange struct {
	ReasonCode string            `json:"reasonCode"`
	Reason     string            `json:"reason"`
	Items      []domain.Evidence `json:"items"`
}

type diffResponse struct {
	From             domain.Classification `json:"from"`
	To               domain.Classification `json:"to"`
	Summary          string                `json:"summary"`
	PrimaryChanged   bool                  `json:"primaryChanged"`
	AddedSecondary   []reasonRef           `json:"addedSecondary"`
	RemovedSecondary []reasonRef           `json:"removedSecondary"`
	ScoreChanges     []scoreChange         `json:"scoreChanges"`
	EvidenceAdded    []evidenceChange      `json:"evidenceAdded"`
	EvidenceRemoved  []evidenceChange      `json:"evidenceRemoved"`
}

func (s *Server) handleDiff(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")
	if _, ok := s.store.User(userID); !ok {
		writeError(w, http.StatusNotFound, "用户不存在")
		return
	}
	history := s.store.History(userID)
	if len(history) < 2 {
		writeError(w, http.StatusBadRequest, "至少需要两个版本才能比较")
		return
	}
	toID := r.URL.Query().Get("to")
	fromID := r.URL.Query().Get("from")
	if toID == "" {
		toID = history[0].ID
	}
	to, ok := s.store.Version(userID, toID)
	if !ok {
		writeError(w, http.StatusNotFound, "目标版本不存在")
		return
	}
	if fromID == "" {
		for _, version := range history {
			if version.Version < to.Version {
				fromID = version.ID
				break
			}
		}
	}
	from, ok := s.store.Version(userID, fromID)
	if !ok {
		writeError(w, http.StatusNotFound, "起始版本不存在")
		return
	}
	if from.Version >= to.Version {
		writeError(w, http.StatusBadRequest, "起始版本必须早于目标版本")
		return
	}
	writeJSON(w, http.StatusOK, buildDiff(from, to))
}

func buildDiff(from, to domain.Classification) diffResponse {
	response := diffResponse{
		From: from, To: to,
		PrimaryChanged:   from.PrimaryReason != to.PrimaryReason,
		AddedSecondary:   []reasonRef{},
		RemovedSecondary: []reasonRef{},
		ScoreChanges:     []scoreChange{},
		EvidenceAdded:    []evidenceChange{},
		EvidenceRemoved:  []evidenceChange{},
	}
	fromReasons := reasonsByCode(from.Reasons)
	toReasons := reasonsByCode(to.Reasons)
	for _, code := range to.SecondaryCodes() {
		if _, ok := fromReasons[code]; !ok || fromReasons[code].Rank == 1 {
			response.AddedSecondary = append(response.AddedSecondary, reasonRef{code, domain.ReasonLabel(code)})
		}
	}
	for _, code := range from.SecondaryCodes() {
		if _, ok := toReasons[code]; !ok {
			response.RemovedSecondary = append(response.RemovedSecondary, reasonRef{code, domain.ReasonLabel(code)})
		}
	}

	codes := unionReasonCodes(from, to)
	for _, code := range codes {
		oldReason, hadReason := fromReasons[code]
		newReason, hasReason := toReasons[code]
		if hadReason || hasReason {
			response.ScoreChanges = append(response.ScoreChanges, scoreChange{
				Code: code, Label: domain.ReasonLabel(code),
				FromRank: oldReason.Rank, ToRank: newReason.Rank,
				FromScore: oldReason.Score, ToScore: newReason.Score,
			})
		}
		added := evidenceDifference(newReason.Evidence, oldReason.Evidence)
		removed := evidenceDifference(oldReason.Evidence, newReason.Evidence)
		if len(added) > 0 {
			response.EvidenceAdded = append(response.EvidenceAdded, evidenceChange{
				ReasonCode: code, Reason: domain.ReasonLabel(code), Items: added,
			})
		}
		if len(removed) > 0 {
			response.EvidenceRemoved = append(response.EvidenceRemoved, evidenceChange{
				ReasonCode: code, Reason: domain.ReasonLabel(code), Items: removed,
			})
		}
	}
	response.Summary = diffSummary(response)
	return response
}

func reasonsByCode(reasons []domain.Reason) map[string]domain.Reason {
	result := make(map[string]domain.Reason, len(reasons))
	for _, reason := range reasons {
		result[reason.Code] = reason
	}
	return result
}

func unionReasonCodes(from, to domain.Classification) []string {
	seen := map[string]bool{}
	result := make([]string, 0)
	for _, code := range append(from.ReasonCodes(), to.ReasonCodes()...) {
		if !seen[code] {
			seen[code] = true
			result = append(result, code)
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		return reasonOrder(result[i]) < reasonOrder(result[j])
	})
	return result
}

func reasonOrder(code string) int {
	for index, reason := range domain.ReasonCatalog {
		if reason.Code == code {
			return index
		}
	}
	return len(domain.ReasonCatalog)
}

func evidenceDifference(left, right []domain.Evidence) []domain.Evidence {
	rightKeys := make(map[string]bool, len(right))
	for _, evidence := range right {
		rightKeys[evidenceKey(evidence)] = true
	}
	result := make([]domain.Evidence, 0)
	for _, evidence := range left {
		if !rightKeys[evidenceKey(evidence)] {
			result = append(result, evidence)
		}
	}
	return result
}

func evidenceKey(evidence domain.Evidence) string {
	return evidence.Source + "\x00" + evidence.Kind + "\x00" + evidence.Title + "\x00" + evidence.Detail
}

func diffSummary(diff diffResponse) string {
	parts := make([]string, 0, 3)
	if diff.PrimaryChanged {
		parts = append(parts, fmt.Sprintf("主因由%s调整为%s",
			domain.ReasonLabel(diff.From.PrimaryReason), domain.ReasonLabel(diff.To.PrimaryReason)))
	}
	if len(diff.AddedSecondary) > 0 {
		parts = append(parts, "新增次因"+joinReasonLabels(diff.AddedSecondary))
	}
	if len(diff.RemovedSecondary) > 0 {
		parts = append(parts, "移除次因"+joinReasonLabels(diff.RemovedSecondary))
	}
	if len(parts) == 0 {
		return "主次因结构未变化，可查看置信度与证据差异。"
	}
	return joinParts(parts)
}

func joinReasonLabels(items []reasonRef) string {
	result := ""
	for index, item := range items {
		if index > 0 {
			result += "、"
		}
		result += item.Label
	}
	return result
}

func joinParts(parts []string) string {
	result := ""
	for index, part := range parts {
		if index > 0 {
			result += "；"
		}
		result += part
	}
	return result + "。"
}
