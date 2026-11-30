package assignment

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"ticketdispatch/internal/domain"
)

const (
	skillWeight    = 60
	capacityWeight = 25
	loadWeight     = 15
)

func Evaluate(teams []domain.Team, ticket domain.Ticket, now time.Time) domain.Assessment {
	candidates := make([]domain.Candidate, 0, len(teams))
	averageLoad := averageLoadPercent(teams)

	for _, team := range teams {
		for _, queue := range team.Queues {
			candidate := evaluateQueue(team, queue, ticket, averageLoad)
			candidate.IsCurrent = team.ID == ticket.AssignedTeamID && queue.ID == ticket.AssignedQueueID
			candidates = append(candidates, candidate)
		}
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Eligible != candidates[j].Eligible {
			return candidates[i].Eligible
		}
		if candidates[i].Score != candidates[j].Score {
			return candidates[i].Score > candidates[j].Score
		}
		if candidates[i].SkillCoverage != candidates[j].SkillCoverage {
			return candidates[i].SkillCoverage > candidates[j].SkillCoverage
		}
		return candidates[i].Headroom > candidates[j].Headroom
	})

	currentIndex := -1
	for i := range candidates {
		if candidates[i].IsCurrent {
			currentIndex = i
			break
		}
	}
	for i := range candidates {
		if !candidates[i].Eligible || candidates[i].IsCurrent {
			continue
		}
		if currentIndex >= 0 && candidates[currentIndex].Eligible &&
			candidates[i].Score <= candidates[currentIndex].Score {
			continue
		}
		candidates[i].Recommended = true
		break
	}

	assessment := domain.Assessment{
		Status:      domain.AssessmentBlocked,
		GeneratedAt: now.UTC(),
		Candidates:  candidates,
		Message:     "没有同时满足技能与容量要求的团队；已阻止自动分派，请扩容或调整技能。",
	}
	for _, candidate := range candidates {
		if candidate.Eligible {
			assessment.Status = domain.AssessmentReady
			assessment.Message = "已找到满足技能与容量的团队，可执行分派。"
			break
		}
	}
	if ticket.AssignedQueueID != "" {
		assessment.Message = "当前工单已有承接队列；可重新校验或改派。"
		if currentIndex >= 0 && candidates[currentIndex].Eligible {
			hasBetter := false
			for _, candidate := range candidates {
				if candidate.Recommended {
					hasBetter = true
					break
				}
			}
			if !hasBetter {
				assessment.Message = "当前队列仍满足条件，且综合评分高于其他可承接候选；无需自动改派。"
			}
		}
	}
	return assessment
}

func evaluateQueue(team domain.Team, queue domain.Queue, ticket domain.Ticket, averageLoad int) domain.Candidate {
	matched, missing := matchSkills(team.Skills, ticket.RequiredSkills)
	coverage := 100
	if len(ticket.RequiredSkills) > 0 {
		coverage = int(math.Round(float64(len(matched)) / float64(len(ticket.RequiredSkills)) * 100))
	}

	loadPercent := 0
	headroom := -queue.Load
	if queue.Capacity > 0 {
		loadPercent = int(math.Round(float64(queue.Load) / float64(queue.Capacity) * 100))
		headroom = queue.Capacity - queue.Load
	}
	capacityScore := clampPercent(100 - loadPercent)
	loadScore := clampPercent(100 - loadPercent)
	score := int(math.Round(
		float64(coverage)*skillWeight/100 +
			float64(capacityScore)*capacityWeight/100 +
			float64(loadScore)*loadWeight/100,
	))

	candidate := domain.Candidate{
		TeamID:        team.ID,
		TeamName:      team.Name,
		TeamShortName: team.ShortName,
		Accent:        team.Accent,
		QueueID:       queue.ID,
		QueueName:     queue.Name,
		Channel:       queue.Channel,
		QueueStatus:   queue.Status,
		Capacity:      queue.Capacity,
		Load:          queue.Load,
		Headroom:      headroom,
		LoadPercent:   loadPercent,
		SkillCoverage: coverage,
		MatchedSkills: matched,
		MissingSkills: missing,
		SkillScore:    coverage,
		CapacityScore: capacityScore,
		LoadScore:     loadScore,
		Score:         score,
	}

	if len(missing) == 0 {
		candidate.Reasons = append(candidate.Reasons,
			fmt.Sprintf("技能全覆盖（%d/%d）", len(matched), len(ticket.RequiredSkills)))
	} else {
		candidate.Conflicts = append(candidate.Conflicts,
			"缺少技能："+strings.Join(missing, "、"))
	}

	if queue.Status != domain.QueueOpen {
		candidate.Conflicts = append(candidate.Conflicts, "队列已暂停接收，分派已被阻止")
	} else if headroom <= 0 {
		candidate.Conflicts = append(candidate.Conflicts,
			fmt.Sprintf("队列已满（%d/%d），不可静默超量分派", queue.Load, queue.Capacity))
	} else {
		candidate.Reasons = append(candidate.Reasons,
			fmt.Sprintf("尚有余量 %d 个（%d/%d）", headroom, queue.Load, queue.Capacity))
	}

	if len(ticket.RequiredSkills) == 0 || len(missing) == 0 {
		if loadPercent <= averageLoad {
			candidate.Reasons = append(candidate.Reasons,
				fmt.Sprintf("负载率 %d%%，低于候选均值 %d%%", loadPercent, averageLoad))
		} else {
			candidate.Reasons = append(candidate.Reasons,
				fmt.Sprintf("负载率 %d%%，高于候选均值 %d%%", loadPercent, averageLoad))
		}
	}

	candidate.Eligible = len(missing) == 0 && queue.Status == domain.QueueOpen && headroom > 0
	return candidate
}

func matchSkills(teamSkills, required []string) ([]string, []string) {
	owned := make(map[string]bool, len(teamSkills))
	for _, skill := range teamSkills {
		owned[skill] = true
	}
	matched := make([]string, 0, len(required))
	missing := make([]string, 0, len(required))
	for _, skill := range required {
		if owned[skill] {
			matched = append(matched, skill)
		} else {
			missing = append(missing, skill)
		}
	}
	return matched, missing
}

func averageLoadPercent(teams []domain.Team) int {
	total, count := 0, 0
	for _, team := range teams {
		for _, queue := range team.Queues {
			if queue.Capacity == 0 {
				continue
			}
			total += int(math.Round(float64(queue.Load) / float64(queue.Capacity) * 100))
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return total / count
}

func clampPercent(value int) int {
	if value < 0 {
		return 0
	}
	if value > 100 {
		return 100
	}
	return value
}

func FindCandidate(assessment domain.Assessment, teamID, queueID string) (domain.Candidate, bool) {
	for _, candidate := range assessment.Candidates {
		if candidate.TeamID == teamID && candidate.QueueID == queueID {
			return candidate, true
		}
	}
	return domain.Candidate{}, false
}

func FindQueue(teams []domain.Team, teamID, queueID string) (*domain.Team, *domain.Queue, bool) {
	for i := range teams {
		if teams[i].ID != teamID {
			continue
		}
		for j := range teams[i].Queues {
			if teams[i].Queues[j].ID == queueID {
				return &teams[i], &teams[i].Queues[j], true
			}
		}
	}
	return nil, nil, false
}
