package main

import "testing"

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s := &Store{dir: t.TempDir()}
	seedMock(s)
	return s
}

func tasksOf(s *Store, contractID string) []Task {
	var out []Task
	for _, task := range s.Tasks {
		if task.ContractID == contractID {
			out = append(out, task)
		}
	}
	return out
}

func TestGenerateCreatesDependentChain(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.GeneratePlan("C-1001"); err != nil {
		t.Fatal(err)
	}
	tasks := tasksOf(s, "C-1001")
	if len(tasks) != len(taskTemplates) {
		t.Fatalf("期望 %d 个任务, 实际 %d", len(taskTemplates), len(tasks))
	}
	if tasks[0].Status != StatusPending {
		t.Errorf("首个任务应为 pending, 实际 %s", tasks[0].Status)
	}
	for i := 1; i < len(tasks); i++ {
		if tasks[i].Status != StatusBlocked {
			t.Errorf("任务 %s 应为 blocked, 实际 %s", tasks[i].ID, tasks[i].Status)
		}
		if len(tasks[i].DependsOn) != 1 || tasks[i].DependsOn[0] != tasks[i-1].ID {
			t.Errorf("任务 %s 依赖不正确: %v", tasks[i].ID, tasks[i].DependsOn)
		}
	}
	if tasks[0].DueDate != addDays("2026-12-15", -90) {
		t.Errorf("到期日计算错误: %s", tasks[0].DueDate)
	}
}

func TestRegenerateMergesDuplicatesKeepingSources(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.GeneratePlan("C-1001"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GeneratePlan("C-1001"); err != nil {
		t.Fatal(err)
	}
	tasks := tasksOf(s, "C-1001")
	if len(tasks) != len(taskTemplates) {
		t.Fatalf("重复生成应合并, 期望 %d 个任务, 实际 %d", len(taskTemplates), len(tasks))
	}
	for _, task := range tasks {
		if len(task.Sources) != 2 {
			t.Errorf("任务 %s 应保留 2 个来源, 实际 %d", task.ID, len(task.Sources))
		}
	}
}

func TestExtendAdjustsUnlockedPendingOnly(t *testing.T) {
	s := newTestStore(t)
	s.GeneratePlan("C-1001")
	tasks := tasksOf(s, "C-1001")
	lockedID := tasks[0].ID
	if err := s.SetTaskLock(lockedID, true); err != nil {
		t.Fatal(err)
	}
	if err := s.ExtendContract("C-1001", "2027-03-15"); err != nil {
		t.Fatal(err)
	}
	for _, task := range tasksOf(s, "C-1001") {
		want := addDays("2027-03-15", task.OffsetDays)
		if task.ID == lockedID {
			if task.DueDate == want {
				t.Errorf("锁定任务 %s 不应被自动移动", task.ID)
			}
			continue
		}
		if task.DueDate != want {
			t.Errorf("任务 %s 到期日应为 %s, 实际 %s", task.ID, want, task.DueDate)
		}
	}
}

func TestOwnerChangeReassignsAdjustableTasks(t *testing.T) {
	s := newTestStore(t)
	s.GeneratePlan("C-1002")
	tasks := tasksOf(s, "C-1002")
	lockedID := tasks[1].ID
	s.SetTaskLock(lockedID, true)
	if err := s.ChangeOwner("C-1002", "赵敏"); err != nil {
		t.Fatal(err)
	}
	for _, task := range tasksOf(s, "C-1002") {
		if task.ID == lockedID {
			if task.Assignee != "李娜" {
				t.Errorf("锁定任务 %s 不应被改派", task.ID)
			}
			continue
		}
		if task.Assignee != "赵敏" {
			t.Errorf("任务 %s 应改派给赵敏, 实际 %s", task.ID, task.Assignee)
		}
	}
}

func TestCompleteUnblocksDependents(t *testing.T) {
	s := newTestStore(t)
	s.GeneratePlan("C-1003")
	tasks := tasksOf(s, "C-1003")
	if err := s.CompleteTask(tasks[0].ID); err != nil {
		t.Fatal(err)
	}
	after := tasksOf(s, "C-1003")
	if after[0].Status != StatusDone {
		t.Errorf("任务 %s 应为 done", after[0].ID)
	}
	if after[1].Status != StatusPending {
		t.Errorf("后继任务 %s 应解除阻塞为 pending, 实际 %s", after[1].ID, after[1].Status)
	}
	if after[2].Status != StatusBlocked {
		t.Errorf("更后续任务 %s 应仍为 blocked, 实际 %s", after[2].ID, after[2].Status)
	}
}

func TestDoneTaskNotAutoAdjusted(t *testing.T) {
	s := newTestStore(t)
	s.GeneratePlan("C-1001")
	tasks := tasksOf(s, "C-1001")
	s.CompleteTask(tasks[0].ID)
	doneDue := tasks[0].DueDate
	s.ExtendContract("C-1001", "2027-06-15")
	s.ChangeOwner("C-1001", "赵敏")
	for _, task := range tasksOf(s, "C-1001") {
		if task.ID == tasks[0].ID {
			if task.DueDate != doneDue || task.Assignee != "张伟" {
				t.Errorf("已完成任务不应被自动调整: %+v", task)
			}
		}
	}
}
