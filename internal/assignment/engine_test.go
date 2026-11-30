package assignment

import (
	"testing"
	"time"

	"ticketdispatch/internal/domain"
)

func TestEvaluateRanksEligibleTeamsByCombinedScore(t *testing.T) {
	teams := []domain.Team{
		{
			ID: "busy", Name: "忙碌组", ShortName: "忙", Accent: "#111111",
			Skills: []string{"退款", "支付"},
			Queues: []domain.Queue{{ID: "busy-q", Capacity: 8, Load: 7, Status: domain.QueueOpen}},
		},
		{
			ID: "quiet", Name: "空闲组", ShortName: "闲", Accent: "#222222",
			Skills: []string{"退款", "支付"},
			Queues: []domain.Queue{{ID: "quiet-q", Capacity: 6, Load: 1, Status: domain.QueueOpen}},
		},
		{
			ID: "full", Name: "满队列组", ShortName: "满", Accent: "#333333",
			Skills: []string{"退款", "支付"},
			Queues: []domain.Queue{{ID: "full-q", Capacity: 4, Load: 4, Status: domain.QueueOpen}},
		},
		{
			ID: "partial", Name: "技能不足组", ShortName: "缺", Accent: "#444444",
			Skills: []string{"退款"},
			Queues: []domain.Queue{{ID: "partial-q", Capacity: 8, Load: 0, Status: domain.QueueOpen}},
		},
	}
	ticket := domain.Ticket{
		ID: "T-test", RequiredSkills: []string{"退款", "支付"}, Status: domain.StatusNew,
	}

	assessment := Evaluate(teams, ticket, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))

	if assessment.Status != domain.AssessmentReady {
		t.Fatalf("expected ready assessment, got %s", assessment.Status)
	}
	if assessment.Candidates[0].TeamID != "quiet" || !assessment.Candidates[0].Recommended {
		t.Fatalf("expected quiet team to be recommended, got %#v", assessment.Candidates[0])
	}

	full, ok := FindCandidate(assessment, "full", "full-q")
	if !ok || full.Eligible {
		t.Fatal("expected full queue to be ineligible")
	}
	if len(full.Conflicts) == 0 {
		t.Fatal("expected a visible capacity conflict")
	}

	partial, ok := FindCandidate(assessment, "partial", "partial-q")
	if !ok || partial.Eligible {
		t.Fatal("expected missing-skill team to be ineligible")
	}
	if partial.SkillCoverage != 50 {
		t.Fatalf("expected 50%% skill coverage, got %d", partial.SkillCoverage)
	}
}

func TestEvaluateBlocksWhenNoTeamHasCapacityAndSkills(t *testing.T) {
	teams := []domain.Team{{
		ID: "full", Name: "满队列组", ShortName: "满",
		Skills: []string{"物流"},
		Queues: []domain.Queue{{ID: "queue", Capacity: 2, Load: 2, Status: domain.QueueOpen}},
	}}
	ticket := domain.Ticket{RequiredSkills: []string{"物流", "投诉"}}

	assessment := Evaluate(teams, ticket, time.Now())

	if assessment.Status != domain.AssessmentBlocked {
		t.Fatalf("expected blocked assessment, got %s", assessment.Status)
	}
	if assessment.Candidates[0].Eligible {
		t.Fatal("candidate must not be eligible")
	}
}

func TestEvaluateDoesNotRecommendLowerScoringAlternative(t *testing.T) {
	teams := []domain.Team{
		{
			ID: "current", Name: "当前组", ShortName: "当",
			Skills: []string{"退款"},
			Queues: []domain.Queue{{ID: "current-q", Capacity: 8, Load: 2, Status: domain.QueueOpen}},
		},
		{
			ID: "other", Name: "其他组", ShortName: "他",
			Skills: []string{"退款"},
			Queues: []domain.Queue{{ID: "other-q", Capacity: 8, Load: 7, Status: domain.QueueOpen}},
		},
	}
	ticket := domain.Ticket{
		RequiredSkills: []string{"退款"}, Status: domain.StatusAssigned,
		AssignedTeamID: "current", AssignedQueueID: "current-q",
	}

	assessment := Evaluate(teams, ticket, time.Now())

	current, _ := FindCandidate(assessment, "current", "current-q")
	other, _ := FindCandidate(assessment, "other", "other-q")
	if !current.Eligible || current.Recommended {
		t.Fatal("current queue should remain valid but not be recommended for move")
	}
	if other.Recommended {
		t.Fatal("lower-scoring alternative must not be recommended")
	}
	if assessment.Message != "当前队列仍满足条件，且综合评分高于其他可承接候选；无需自动改派。" {
		t.Fatalf("unexpected assessment message: %s", assessment.Message)
	}
}
