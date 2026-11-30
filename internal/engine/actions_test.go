package engine

import (
	"errors"
	"testing"
	"time"

	"followup/internal/models"
)

func TestAcceptCreatesTaskWithBasisSnapshot(t *testing.T) {
	eng, storage := testEngine(t, fixedClock())
	suggestions, err := eng.Generate("cus-1")
	if err != nil {
		t.Fatal(err)
	}
	quote := findSuggestion(t, suggestions, "send_quote")

	task, err := eng.Accept(quote.ID, AcceptInput{})
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	if task.Status != models.TaskNotStarted || task.SuggestionID != quote.ID {
		t.Fatalf("任务字段异常: %+v", task)
	}
	if task.ScheduledAt == nil {
		t.Fatal("未指定时间时应自动写入日历空档")
	}
	if len(task.Basis) != len(quote.Basis) {
		t.Fatalf("任务应保存候选依据快照，期望 %d 条实际 %d 条", len(quote.Basis), len(task.Basis))
	}

	data := storage.Snapshot()
	for _, sug := range data.Suggestions {
		if sug.ID == quote.ID && sug.Status != models.SuggestionAccepted {
			t.Fatalf("采纳后候选状态应为 accepted，实际 %s", sug.Status)
		}
	}

	// 再次生成时，已采纳候选不会被重复推荐。
	regenerated, err := eng.Generate("cus-1")
	if err != nil {
		t.Fatal(err)
	}
	pendingQuote := models.Suggestion{}
	for _, sug := range regenerated {
		if sug.Type == "send_quote" && sug.Status == models.SuggestionPending {
			pendingQuote = sug
		}
	}
	if pendingQuote.ID == "" {
		t.Fatal("应重新生成同类候选")
	}
	if !pendingQuote.Conflict {
		t.Fatal("与已创建开放任务重复的候选必须标记冲突")
	}
	foundTask := false
	for _, reason := range pendingQuote.Conflicts {
		if contains(reason, task.ID) {
			foundTask = true
		}
	}
	if !foundTask {
		t.Fatalf("冲突原因应指向重复任务 %s: %v", task.ID, pendingQuote.Conflicts)
	}
}

func TestDismissReasonSurfacesOnRegeneration(t *testing.T) {
	eng, _ := testEngine(t, fixedClock())
	first, err := eng.Generate("cus-1")
	if err != nil {
		t.Fatal(err)
	}
	quote := findSuggestion(t, first, "send_quote")
	if err := eng.Dismiss(quote.ID, "客户要求下月再报价"); err != nil {
		t.Fatalf("dismiss: %v", err)
	}

	second, err := eng.Generate("cus-1")
	if err != nil {
		t.Fatal(err)
	}
	var again models.Suggestion
	for _, sug := range second {
		if sug.Type == "send_quote" && sug.Status == models.SuggestionPending {
			again = sug
		}
	}
	if again.ID == "" {
		t.Fatal("应重新生成 pending 的同类候选")
	}
	if !again.Conflict {
		t.Fatal("重新生成的同类候选应携带历史忽略冲突")
	}
	found := false
	for _, reason := range again.Conflicts {
		if contains(reason, "客户要求下月再报价") {
			found = true
		}
	}
	if !found {
		t.Fatalf("冲突原因未带出历史忽略原因: %v", again.Conflicts)
	}
}

func TestDismissRequiresReason(t *testing.T) {
	eng, _ := testEngine(t, fixedClock())
	got, err := eng.Generate("cus-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := eng.Dismiss(got[0].ID, "  "); err == nil {
		t.Fatal("空原因不应被接受")
	}
}

func TestRevokeOnlyNotStartedTask(t *testing.T) {
	eng, storage := testEngine(t, fixedClock())

	// 进行中的任务不能撤销。
	if _, err := eng.Revoke("task-2", "客户要求暂停"); !errors.Is(err, ErrNotRevocable) {
		t.Fatalf("进行中任务应返回 ErrNotRevocable，实际 %v", err)
	}

	task, err := eng.Revoke("task-1", "客户状态变化，演示取消")
	if err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if task.Status != models.TaskCanceled {
		t.Fatalf("撤销后状态应为 canceled，实际 %s", task.Status)
	}

	data := storage.Snapshot()
	for _, sug := range data.Suggestions {
		if sug.ID == task.SuggestionID && sug.Status != models.SuggestionDismissed {
			t.Fatalf("来源候选应回退为 dismissed，实际 %s", sug.Status)
		}
	}

	if _, err := eng.Revoke("task-1", "再次撤销"); !errors.Is(err, ErrNotRevocable) {
		t.Fatalf("已撤销任务不能重复撤销，实际 %v", err)
	}
}

func TestStatusChangeMakesTaskRevocableWarning(t *testing.T) {
	eng, _ := testEngine(t, fixedClock())

	customer, err := eng.ChangeCustomerStatus("cus-1", models.StatusChurned)
	if err != nil {
		t.Fatalf("change status: %v", err)
	}
	if customer.Status != models.StatusChurned {
		t.Fatalf("客户状态未生效: %s", customer.Status)
	}

	data := eng.store.Snapshot()
	if len(data.StatusChanges) == 0 {
		t.Fatal("状态变更应写入历史")
	}
	last := data.StatusChanges[len(data.StatusChanges)-1]
	if last.CustomerID != "cus-1" || last.From != "active" || last.To != "churned" {
		t.Fatalf("状态变更历史异常: %+v", last)
	}

	// 未开始任务在客户流失后仍可撤销，规则层不限制；
	// 撤销动作本身应成功，前端通过 revocable/warnings 提示。
	task, err := eng.Revoke("task-1", "客户流失，动作不再适用")
	if err != nil {
		t.Fatalf("revoke after status change: %v", err)
	}
	if task.Status != models.TaskCanceled {
		t.Fatalf("任务应被撤销，实际 %s", task.Status)
	}
}

func TestFindFreeSlotSkipsBusyIntervals(t *testing.T) {
	now := fixedClock()
	events := []models.CalendarEvent{{
		ID:    "evt-x",
		Title: "占用",
		Start: time.Date(2026, 12, 1, 9, 0, 0, 0, now.Location()),
		End:   time.Date(2026, 12, 1, 12, 0, 0, 0, now.Location()),
	}}
	slot := findFreeSlot(now, 30, events, nil)
	if slot == nil {
		t.Fatal("应在午后找到空档")
	}
	if slot.Before(time.Date(2026, 12, 1, 12, 0, 0, 0, now.Location())) {
		t.Fatalf("空档不应落在忙时内: %v", slot)
	}
}
