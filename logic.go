package main

import "fmt"

// taskTemplate 续约任务模板：相对合同到期日的偏移与依赖链。
var taskTemplates = []struct {
	Kind       string
	Title      string
	OffsetDays int
}{
	{"intent", "续约意向确认", -90},
	{"quote", "续约报价方案", -60},
	{"draft", "续约合同起草", -30},
	{"sign", "签署跟进", -7},
	{"effect", "续约生效确认", 0},
}

// GeneratePlan 为合同生成续约计划与任务；重复任务（同合同同类型）先合并并保留来源。
func (s *Store) GeneratePlan(contractID string) (*RenewalPlan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.findContractLocked(contractID)
	if c == nil {
		return nil, fmt.Errorf("合同 %s 不存在", contractID)
	}
	plan := RenewalPlan{ID: s.nextID("plan"), ContractID: c.ID, CreatedAt: nowISO()}
	s.Plans = append(s.Plans, plan)

	var prevID string
	for _, tpl := range taskTemplates {
		source := fmt.Sprintf("计划 %s 模板 %s", plan.ID, tpl.Kind)
		if existing := s.findTaskByKindLocked(c.ID, tpl.Kind); existing != nil {
			// 重复任务：合并来源，不新建。
			existing.Sources = appendUnique(existing.Sources, source)
			s.logLocked("merge", fmt.Sprintf("任务 %s(%s) 与新生成任务重复，已合并来源", existing.ID, tpl.Kind))
			prevID = existing.ID
			continue
		}
		t := Task{
			ID:         s.nextID("task"),
			PlanID:     plan.ID,
			ContractID: c.ID,
			Kind:       tpl.Kind,
			Title:      tpl.Title,
			OffsetDays: tpl.OffsetDays,
			DueDate:    addDays(c.EndDate, tpl.OffsetDays),
			Status:     StatusPending,
			Assignee:   c.Owner,
			Sources:    []string{source},
		}
		if prevID != "" {
			t.DependsOn = []string{prevID}
			t.Status = StatusBlocked
		}
		s.Tasks = append(s.Tasks, t)
		prevID = t.ID
	}
	s.logLocked("generate", fmt.Sprintf("为合同 %s(%s) 生成续约计划 %s", c.ID, c.Customer, plan.ID))
	return &plan, s.saveLocked()
}

func (s *Store) findTaskByKindLocked(contractID, kind string) *Task {
	for i := range s.Tasks {
		t := &s.Tasks[i]
		if t.ContractID == contractID && t.Kind == kind && t.Status != StatusCancelled {
			return t
		}
	}
	return nil
}

func appendUnique(list []string, v string) []string {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}

// adjustableLocked 判断任务是否可被系统自动调整：未开始且未人工锁定。
func adjustable(t *Task) bool {
	return !t.Locked && (t.Status == StatusPending || t.Status == StatusBlocked)
}

// ExtendContract 合同延期：自动重排未开始且未锁定任务的到期日。
func (s *Store) ExtendContract(contractID, newEnd string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.findContractLocked(contractID)
	if c == nil {
		return fmt.Errorf("合同 %s 不存在", contractID)
	}
	old := c.EndDate
	c.EndDate = newEnd
	c.Status = "active"
	s.logLocked("extend", fmt.Sprintf("合同 %s 延期: %s -> %s", c.ID, old, newEnd))
	for i := range s.Tasks {
		t := &s.Tasks[i]
		if t.ContractID != c.ID || !adjustable(t) {
			continue
		}
		nd := addDays(newEnd, t.OffsetDays)
		if nd != t.DueDate {
			s.logLocked("adjust", fmt.Sprintf("任务 %s(%s) 到期日自动调整: %s -> %s", t.ID, t.Title, t.DueDate, nd))
			t.DueDate = nd
		}
	}
	return s.saveLocked()
}

// ChangeOwner 客户经理切换：未开始且未锁定任务自动改派给新负责人。
func (s *Store) ChangeOwner(contractID, newOwner string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.findContractLocked(contractID)
	if c == nil {
		return fmt.Errorf("合同 %s 不存在", contractID)
	}
	old := c.Owner
	c.Owner = newOwner
	s.logLocked("owner", fmt.Sprintf("合同 %s 客户经理切换: %s -> %s", c.ID, old, newOwner))
	for i := range s.Tasks {
		t := &s.Tasks[i]
		if t.ContractID != c.ID || !adjustable(t) {
			continue
		}
		if t.Assignee != newOwner {
			s.logLocked("adjust", fmt.Sprintf("任务 %s(%s) 负责人自动改派: %s -> %s", t.ID, t.Title, t.Assignee, newOwner))
			t.Assignee = newOwner
		}
	}
	return s.saveLocked()
}

// CompleteTask 完成任务并解锁后继任务。
func (s *Store) CompleteTask(taskID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	t := s.findTaskLocked(taskID)
	if t == nil {
		return fmt.Errorf("任务 %s 不存在", taskID)
	}
	if t.Status == StatusDone {
		return fmt.Errorf("任务 %s 已完成", taskID)
	}
	t.Status = StatusDone
	s.logLocked("complete", fmt.Sprintf("任务 %s(%s) 已完成", t.ID, t.Title))
	s.refreshBlockedLocked(t.ContractID)
	return s.saveLocked()
}

// refreshBlockedLocked 重新计算合同下任务的阻塞状态：依赖全部完成则解除阻塞。
func (s *Store) refreshBlockedLocked(contractID string) {
	done := map[string]bool{}
	for _, t := range s.Tasks {
		if t.Status == StatusDone {
			done[t.ID] = true
		}
	}
	for i := range s.Tasks {
		t := &s.Tasks[i]
		if t.ContractID != contractID {
			continue
		}
		ready := true
		for _, dep := range t.DependsOn {
			if !done[dep] {
				ready = false
				break
			}
		}
		switch {
		case t.Status == StatusBlocked && ready:
			t.Status = StatusPending
			s.logLocked("adjust", fmt.Sprintf("任务 %s(%s) 依赖已满足，解除阻塞", t.ID, t.Title))
		case t.Status == StatusPending && !ready && len(t.DependsOn) > 0:
			t.Status = StatusBlocked
		}
	}
}

// SetTaskLock 人工锁定/解锁任务。锁定的任务不被自动移动或改派。
func (s *Store) SetTaskLock(taskID string, locked bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	t := s.findTaskLocked(taskID)
	if t == nil {
		return fmt.Errorf("任务 %s 不存在", taskID)
	}
	t.Locked = locked
	if locked {
		s.logLocked("lock", fmt.Sprintf("任务 %s(%s) 已人工锁定", t.ID, t.Title))
	} else {
		s.logLocked("lock", fmt.Sprintf("任务 %s(%s) 已解除锁定", t.ID, t.Title))
	}
	return s.saveLocked()
}
