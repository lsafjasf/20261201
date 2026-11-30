package main

import (
	"path/filepath"
	"sync"
	"testing"
)

func testService(t *testing.T) (*Service, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "store.json")
	store, err := NewStore(path)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return NewService(store, NewMockModel()), path
}

func resolveSeedConflict(t *testing.T, service *Service, chooseIncoming bool) *StateResponse {
	t.Helper()
	state, err := service.TicketState("T-2026-1842")
	if err != nil {
		t.Fatalf("TicketState: %v", err)
	}
	if len(state.Work.Conflicts) != 1 {
		t.Fatalf("expected one seeded conflict, got %d", len(state.Work.Conflicts))
	}
	conflict := state.Work.Conflicts[0]
	versionID := conflict.Current.ID
	if chooseIncoming {
		versionID = conflict.Incoming.ID
	}
	if err := service.ResolveConflict("T-2026-1842", conflict.ID, ResolveConflictRequest{
		Actor: "chenxia", VersionID: versionID, MutationID: "resolve-seed-test",
	}); err != nil {
		t.Fatalf("ResolveConflict: %v", err)
	}
	returned, err := service.TicketState("T-2026-1842")
	if err != nil {
		t.Fatalf("TicketState after resolve: %v", err)
	}
	return returned
}

func TestSeedConflictResolveAndPersistence(t *testing.T) {
	service, path := testService(t)
	state, err := service.TicketState("T-2026-1842")
	if err != nil {
		t.Fatalf("TicketState: %v", err)
	}
	if state.Work.OpenConflicts != 1 {
		t.Fatalf("open conflicts = %d, want 1", state.Work.OpenConflicts)
	}
	field := state.Work.Fields[fieldSuggestion]
	if field.Version != 2 {
		t.Fatalf("active suggestion version = %d, want 2", field.Version)
	}
	if len(field.History) != 3 {
		t.Fatalf("suggestion history = %d, want 3", len(field.History))
	}
	conflict := state.Work.Conflicts[0]
	if conflict.Current.Author.Name != "陈夏" || conflict.Incoming.Author.Name != "林乔" {
		t.Fatalf("unexpected conflict authors: %s / %s", conflict.Current.Author.Name, conflict.Incoming.Author.Name)
	}

	if err := service.ResolveConflict("T-2026-1842", conflict.ID, ResolveConflictRequest{
		Actor: "chenxia", VersionID: conflict.Incoming.ID, MutationID: "resolve-persist-test",
	}); err != nil {
		t.Fatalf("ResolveConflict: %v", err)
	}

	reloadedStore, err := NewStore(path)
	if err != nil {
		t.Fatalf("reload NewStore: %v", err)
	}
	reloaded := NewService(reloadedStore, NewMockModel())
	after, err := reloaded.TicketState("T-2026-1842")
	if err != nil {
		t.Fatalf("reloaded TicketState: %v", err)
	}
	if after.Work.OpenConflicts != 0 {
		t.Fatalf("reloaded open conflicts = %d, want 0", after.Work.OpenConflicts)
	}
	suggestion := after.Work.Fields[fieldSuggestion]
	if suggestion.Version != 3 {
		t.Fatalf("reloaded active version = %d, want 3", suggestion.Version)
	}
	if len(suggestion.History) != 3 {
		t.Fatalf("resolved history changed, got %d versions", len(suggestion.History))
	}
	if after.Work.Conflicts[0].Status != "resolved" {
		t.Fatalf("conflict status = %q, want resolved", after.Work.Conflicts[0].Status)
	}
}

func TestFieldLevelMergeAndConflict(t *testing.T) {
	service, _ := testService(t)
	state := resolveSeedConflict(t, service, true)
	baseSummary := state.Work.Fields[fieldSummary].VersionID
	baseReply := state.Work.Fields[fieldReply].VersionID
	baseSuggestion := "suggestion-v1"
	revision := state.Work.Revision

	if err := service.SaveFields("T-2026-1842", SaveFieldsRequest{
		Actor: "chenxia", MutationID: "merge-summary", Base: map[string]string{fieldSummary: baseSummary},
		Values: map[string]string{fieldSummary: "客户反馈两笔 ¥288 重复扣款，要求今日处理并确认会员时长。"},
	}); err != nil {
		t.Fatalf("save summary: %v", err)
	}
	if err := service.SaveFields("T-2026-1842", SaveFieldsRequest{
		Actor: "linqiao", MutationID: "merge-reply", Base: map[string]string{fieldReply: baseReply},
		Values: map[string]string{fieldReply: "周岚您好，已为您登记重复扣款退款，退款不影响会员有效期。"},
	}); err != nil {
		t.Fatalf("save reply: %v", err)
	}

	state, err := service.TicketState("T-2026-1842")
	if err != nil {
		t.Fatalf("TicketState: %v", err)
	}
	if state.Work.OpenConflicts != 0 {
		t.Fatalf("different fields should auto-merge, got %d conflicts", state.Work.OpenConflicts)
	}
	if state.Work.Fields[fieldSummary].Version != 2 || state.Work.Fields[fieldReply].Version != 2 {
		t.Fatalf("expected summary and reply at v2")
	}
	if state.Work.Revision != revision+2 {
		t.Fatalf("revision = %d, want %d", state.Work.Revision, revision+2)
	}

	if err := service.SaveFields("T-2026-1842", SaveFieldsRequest{
		Actor: "chenxia", MutationID: "merge-summary", Base: map[string]string{fieldSummary: baseSummary},
		Values: map[string]string{fieldSummary: "这条重复提交不应产生新版本。"},
	}); err != nil {
		t.Fatalf("idempotent save: %v", err)
	}
	state, _ = service.TicketState("T-2026-1842")
	if state.Work.Fields[fieldSummary].Version != 2 {
		t.Fatalf("duplicate mutation created a new version")
	}

	if err := service.SaveFields("T-2026-1842", SaveFieldsRequest{
		Actor: "linqiao", MutationID: "conflict-suggestion",
		Base:   map[string]string{fieldSuggestion: baseSuggestion},
		Values: map[string]string{fieldSuggestion: "先核对支付流水，再向客户说明退款进度。"},
	}); err != nil {
		t.Fatalf("stale suggestion save should return state: %v", err)
	}
	state, _ = service.TicketState("T-2026-1842")
	if state.Work.OpenConflicts != 1 {
		t.Fatalf("open conflicts = %d, want 1", state.Work.OpenConflicts)
	}
	suggestion := state.Work.Fields[fieldSuggestion]
	if suggestion.Version != 3 || len(suggestion.History) != 4 {
		t.Fatalf("conflict should preserve active v3 and add incoming v4")
	}
	if suggestion.OpenConflict.Incoming.Author.Name != "林乔" {
		t.Fatalf("incoming author = %q, want 林乔", suggestion.OpenConflict.Incoming.Author.Name)
	}
}

func TestVersionRestoreSurvivesReload(t *testing.T) {
	service, path := testService(t)
	state := resolveSeedConflict(t, service, true)
	originalValue := ""
	for _, version := range state.Work.Fields[fieldSuggestion].History {
		if version.ID == "suggestion-v1" {
			originalValue = version.Value
			break
		}
	}
	if originalValue == "" {
		t.Fatal("missing original AI suggestion version")
	}

	if err := service.ActivateVersion("T-2026-1842", "suggestion-v1", ActivateVersionRequest{
		Actor: "linqiao", MutationID: "restore-old-version",
	}); err != nil {
		t.Fatalf("ActivateVersion: %v", err)
	}

	reloadedStore, err := NewStore(path)
	if err != nil {
		t.Fatalf("reload NewStore: %v", err)
	}
	reloaded := NewService(reloadedStore, NewMockModel())
	after, err := reloaded.TicketState("T-2026-1842")
	if err != nil {
		t.Fatalf("TicketState after reload: %v", err)
	}
	field := after.Work.Fields[fieldSuggestion]
	if field.Value != originalValue {
		t.Fatalf("restored value does not match original AI version")
	}
	if field.Version != 4 {
		t.Fatalf("restored version = %d, want 4", field.Version)
	}
	last := field.History[len(field.History)-1]
	if last.ChangeKind != "restored" || last.RestoredFrom != "suggestion-v1" {
		t.Fatalf("restore metadata = %#v", last)
	}
	if last.Source.Type != "ai" {
		t.Fatalf("restored version lost original source: %#v", last.Source)
	}
}

func TestSnapshotAcceptAndSendAreIdempotent(t *testing.T) {
	service, path := testService(t)
	resolveSeedConflict(t, service, true)

	first, err := service.AcceptSnapshot("T-2026-1842", AcceptSnapshotRequest{
		Actor: "chenxia", MutationID: "accept-once",
	})
	if err != nil {
		t.Fatalf("AcceptSnapshot: %v", err)
	}
	second, err := service.AcceptSnapshot("T-2026-1842", AcceptSnapshotRequest{
		Actor: "chenxia", MutationID: "accept-once",
	})
	if err != nil {
		t.Fatalf("AcceptSnapshot retry: %v", err)
	}
	if first.ID != second.ID {
		t.Fatalf("accept retry created different snapshots: %s / %s", first.ID, second.ID)
	}
	state, _ := service.TicketState("T-2026-1842")
	if len(state.Snapshots) != 1 || state.Work.PendingSends != 1 {
		t.Fatalf("expected one pending snapshot, got %d", len(state.Snapshots))
	}

	const workers = 8
	start := make(chan struct{})
	results := make(chan *SendResult, workers)
	errorsSeen := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			result, sendErr := service.SendSnapshot("T-2026-1842", first.ID, SendSnapshotRequest{IdempotencyKey: first.ID})
			if sendErr != nil {
				errorsSeen <- sendErr
				return
			}
			results <- result
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	close(errorsSeen)
	for sendErr := range errorsSeen {
		t.Fatalf("concurrent send: %v", sendErr)
	}

	alreadySent := 0
	for result := range results {
		if result.AlreadySent {
			alreadySent++
		}
	}
	if alreadySent != workers-1 {
		t.Fatalf("alreadySent = %d, want %d", alreadySent, workers-1)
	}

	reloadedStore, err := NewStore(path)
	if err != nil {
		t.Fatalf("reload NewStore: %v", err)
	}
	reloaded := NewService(reloadedStore, NewMockModel())
	after, err := reloaded.TicketState("T-2026-1842")
	if err != nil {
		t.Fatalf("TicketState after reload: %v", err)
	}
	if len(after.Ticket.Replies) != 1 {
		t.Fatalf("ticket replies = %d, want exactly 1", len(after.Ticket.Replies))
	}
	if after.Snapshots[0].Status != "sent" {
		t.Fatalf("snapshot status = %q, want sent", after.Snapshots[0].Status)
	}
	if after.Snapshots[0].TicketReplyID != after.Ticket.Replies[0].ID {
		t.Fatalf("snapshot does not reference the written reply")
	}

	badKey, err := reloaded.SendSnapshot("T-2026-1842", first.ID, SendSnapshotRequest{IdempotencyKey: "different-key"})
	if err == nil || badKey != nil {
		t.Fatalf("mismatched idempotency key should fail, got %#v / %v", badKey, err)
	}
}
