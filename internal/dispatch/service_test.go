package dispatch

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"ticketdispatch/internal/domain"
	"ticketdispatch/internal/store"
)

func TestAutoAssignmentBlocksWithoutMutatingState(t *testing.T) {
	service, _ := newTestService(t)
	before := service.Snapshot()

	_, err := service.Assign("T-2482", AssignRequest{Mode: domain.ModeAuto})
	var serviceError *ServiceError
	if !errors.As(err, &serviceError) || serviceError.Code != "no_eligible_team" {
		t.Fatalf("expected no_eligible_team, got %v", err)
	}
	if serviceError.Assessment == nil || serviceError.Assessment.Status != domain.AssessmentBlocked {
		t.Fatal("expected blocked assessment in error")
	}

	after := service.Snapshot()
	if !reflect.DeepEqual(before, after) {
		t.Fatal("blocked assignment must not mutate tickets, queues or history")
	}
}

func TestManualAssignmentRequiresReasonAndUpdatesPersistedLoad(t *testing.T) {
	service, dataDir := newTestService(t)

	_, err := service.Assign("T-2481", AssignRequest{
		TeamID: "team-refund", QueueID: "queue-refund", Mode: domain.ModeManual, Reason: "   ",
	})
	var serviceError *ServiceError
	if !errors.As(err, &serviceError) || serviceError.Code != "reason_required" {
		t.Fatalf("expected reason_required, got %v", err)
	}
	if got := queueLoad(service.Snapshot(), "team-refund"); got != 6 {
		t.Fatalf("blocked assignment changed queue load to %d", got)
	}

	result, err := service.Assign("T-2481", AssignRequest{
		TeamID: "team-refund", QueueID: "queue-refund", Mode: domain.ModeManual,
		Reason: "客户要求退款专员继续跟进", AssignedBy: "客服 0832",
	})
	if err != nil {
		t.Fatalf("manual assignment failed: %v", err)
	}
	if result.Ticket.AssignedQueueID != "queue-refund" || result.Record.Status != domain.RecordSucceeded {
		t.Fatalf("unexpected assignment result: %#v", result)
	}
	if got := queueLoad(service.Snapshot(), "team-refund"); got != 7 {
		t.Fatalf("expected persisted queue load 7, got %d", got)
	}

	reopenedStore, err := store.Open(dataDir)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	if got := queueLoad(reopenedStore.Snapshot(), "team-refund"); got != 7 {
		t.Fatalf("expected queue load 7 after reload, got %d", got)
	}
}

func TestDispatchFailureRestoresOriginalQueueAndPreservesRecord(t *testing.T) {
	service, _ := newTestService(t)
	if _, err := service.Assign("T-2481", AssignRequest{Mode: domain.ModeAuto}); err != nil {
		t.Fatalf("initial auto assignment failed: %v", err)
	}
	if got := queueLoad(service.Snapshot(), "team-member"); got != 4 {
		t.Fatalf("expected member queue load 4, got %d", got)
	}
	beforeAuto := service.Snapshot()
	_, err := service.Assign("T-2481", AssignRequest{Mode: domain.ModeAuto})
	var optimalError *ServiceError
	if !errors.As(err, &optimalError) || optimalError.Code != "current_is_optimal" {
		t.Fatalf("expected current_is_optimal, got %v", err)
	}
	if !reflect.DeepEqual(beforeAuto, service.Snapshot()) {
		t.Fatal("auto reassignment to a lower-scoring queue must not mutate state")
	}

	result, err := service.Assign("T-2481", AssignRequest{
		TeamID: "team-refund", QueueID: "queue-refund", Mode: domain.ModeManual,
		Reason: "故障演练：验证原队列回滚", SimulateFailure: true,
	})
	var serviceError *ServiceError
	if !errors.As(err, &serviceError) || serviceError.Code != "dispatch_failed" {
		t.Fatalf("expected dispatch_failed, got %v", err)
	}
	if result == nil || !result.RolledBack {
		t.Fatal("expected rolled back result")
	}
	if result.Record.Status != domain.RecordRolledBack {
		t.Fatalf("expected rolled_back record, got %s", result.Record.Status)
	}
	if result.Record.Original.AssignedQueueID != "queue-member" {
		t.Fatalf("expected original queue in record, got %s", result.Record.Original.AssignedQueueID)
	}

	ticket, ok := service.Ticket("T-2481")
	if !ok || ticket.AssignedQueueID != "queue-member" || ticket.AssignedTeamID != "team-member" {
		t.Fatalf("ticket was not restored to original queue: %#v", ticket)
	}
	if got := queueLoad(service.Snapshot(), "team-member"); got != 4 {
		t.Fatalf("rollback changed member load to %d", got)
	}
	if got := queueLoad(service.Snapshot(), "team-refund"); got != 6 {
		t.Fatalf("rollback changed refund load to %d", got)
	}

	history, err := service.History("T-2481")
	if err != nil {
		t.Fatalf("read history: %v", err)
	}
	foundRollback := false
	for _, record := range history.Assignments {
		if record.Status == domain.RecordRolledBack {
			foundRollback = record.ID == result.Record.ID
		}
	}
	if !foundRollback {
		t.Fatal("rollback record was not persisted")
	}
}

func TestStatusChangeRevalidatesAndReleasesQueueSlot(t *testing.T) {
	service, _ := newTestService(t)
	if got := queueLoad(service.Snapshot(), "team-account"); got != 2 {
		t.Fatalf("unexpected initial account load: %d", got)
	}

	resolved, err := service.UpdateStatus("T-2479", StatusRequest{
		Status: domain.StatusResolved, Note: "客户确认问题解决", By: "客服 0832",
	})
	if err != nil {
		t.Fatalf("resolve ticket: %v", err)
	}
	if !resolved.Released || !resolved.Valid || resolved.Ticket.AssignedQueueID != "" {
		t.Fatalf("expected slot release on resolve: %#v", resolved)
	}
	if got := queueLoad(service.Snapshot(), "team-account"); got != 1 {
		t.Fatalf("expected account load 1 after release, got %d", got)
	}

	reopened, err := service.UpdateStatus("T-2479", StatusRequest{
		Status: domain.StatusReopened, Note: "客户反馈问题复现", By: "客服 0832",
	})
	if err != nil {
		t.Fatalf("reopen ticket: %v", err)
	}
	if !reopened.Valid || reopened.Ticket.AssignedQueueID != "" {
		t.Fatalf("reopen must revalidate without silently assigning: %#v", reopened)
	}
	if reopened.Assessment.Status != domain.AssessmentReady {
		t.Fatalf("expected ready candidates after reopen, got %s", reopened.Assessment.Status)
	}
}

func TestStatusChangeFlagsBlockedRevalidation(t *testing.T) {
	service, _ := newTestService(t)
	result, err := service.UpdateStatus("T-2482", StatusRequest{
		Status: domain.StatusInProgress, Note: "尝试恢复处理", By: "客服 0832",
	})
	if err != nil {
		t.Fatalf("update blocked ticket status: %v", err)
	}
	if result.Valid || result.Ticket.AssignedQueueID != "" {
		t.Fatalf("expected blocked revalidation without silent assignment: %#v", result)
	}
	if result.Ticket.RevalidationNote == "" {
		t.Fatal("expected a visible revalidation conflict")
	}
}

func newTestService(t *testing.T) (*Service, string) {
	t.Helper()
	dataDir := t.TempDir()
	for _, name := range []string{"teams.json", "tickets.json", "history.json"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "data", name))
		if err != nil {
			t.Fatalf("read fixture %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dataDir, name), data, 0o600); err != nil {
			t.Fatalf("write fixture %s: %v", name, err)
		}
	}
	storage, err := store.Open(dataDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return New(storage), dataDir
}

func queueLoad(state store.State, teamID string) int {
	for _, team := range state.Teams {
		if team.ID == teamID && len(team.Queues) > 0 {
			return team.Queues[0].Load
		}
	}
	return -1
}
