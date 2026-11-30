package service

import (
	"fmt"

	"resumereview/internal/model"
)

// DecideRequest 是逐字段决策请求，ExpectedRev 为前端读到的字段版本号。
type DecideRequest struct {
	Field       string `json:"field"`
	Action      string `json:"action"`
	Reviewer    string `json:"reviewer"`
	ExpectedRev int    `json:"expected_rev"`
	Note        string `json:"note"`
}

// Decide 对单个字段执行采纳或拒绝；版本号不匹配时登记冲突并拒绝写入。
func (s *Service) Decide(candidateID string, req DecideRequest) (*model.Candidate, error) {
	if req.Action != model.ActionAccept && req.Action != model.ActionReject {
		return nil, fmt.Errorf("不支持的操作 %q，仅允许 accept/reject", req.Action)
	}
	if req.Reviewer == "" {
		return nil, fmt.Errorf("缺少审核人标识")
	}

	var decisionErr *DecisionError
	c, err := s.store.Update(candidateID, func(c *model.Candidate) error {
		fs, ok := c.Fields[req.Field]
		if !ok {
			return fmt.Errorf("未知字段 %q", req.Field)
		}

		if fs.Rev != req.ExpectedRev {
			conflict := model.ConflictRecord{
				ID:              s.nextID(c),
				At:              now(),
				Field:           req.Field,
				AttemptedBy:     req.Reviewer,
				AttemptedAction: req.Action,
				AttemptedValue:  fs.Current,
				ExpectedRev:     req.ExpectedRev,
				CurrentRev:      fs.Rev,
				CurrentValue:    fs.Current,
				CurrentBy:       fs.UpdatedBy,
			}
			c.Conflicts = append(c.Conflicts, conflict)
			s.appendAudit(c, model.AuditEvent{
				Action: model.ActionConflict, Field: req.Field, Reviewer: req.Reviewer,
				FromValue: fs.Current, RevBefore: req.ExpectedRev, RevAfter: fs.Rev,
				Note: "并发修改冲突，拒绝后写覆盖",
			})
			decisionErr = &DecisionError{Conflict: &conflict}
			return nil
		}

		fromStatus := fs.Status
		if req.Action == model.ActionAccept {
			fs.Status = model.StatusAccepted
		} else {
			fs.Status = model.StatusRejected
		}
		fs.UpdatedBy = req.Reviewer
		fs.UpdatedAt = now()
		fs.Rev++
		markConflictResolved(c, req.Field)

		note := req.Note
		if note == "" {
			if req.Action == model.ActionAccept {
				note = "采纳当前字段值"
			} else {
				note = "拒绝当前字段值，保留待人工处理"
			}
		}
		s.appendAudit(c, model.AuditEvent{
			Action: req.Action, Field: req.Field, Reviewer: req.Reviewer,
			Version: fs.SourceVersion, ToValue: fs.Current, ToSource: fs.SourceVersion,
			RevBefore: fs.Rev - 1, RevAfter: fs.Rev,
			Note: fmt.Sprintf("状态 %s -> %s；%s", fromStatus, req.Action, note),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if decisionErr != nil {
		return c, decisionErr
	}
	return c, nil
}

// Rollback 将字段回退到历史上出现过的某个字段值与来源版本。
func (s *Service) Rollback(candidateID, field, targetEventID, reviewer string) (*model.Candidate, error) {
	if reviewer == "" {
		return nil, fmt.Errorf("缺少审核人标识")
	}
	return s.store.Update(candidateID, func(c *model.Candidate) error {
		fs, ok := c.Fields[field]
		if !ok {
			return fmt.Errorf("未知字段 %q", field)
		}
		var target model.AuditEvent
		found := false
		for _, ev := range c.Audit {
			if ev.ID == targetEventID && ev.Field == field {
				target, found = ev, true
			}
		}
		if !found {
			return fmt.Errorf("找不到回退目标记录 %s", targetEventID)
		}

		oldValue, oldSource, oldRev := fs.Current, fs.SourceVersion, fs.Rev
		fs.Current = target.ToValue
		fs.SourceVersion = target.Version
		fs.Status = model.StatusPending
		fs.UpdatedBy = reviewer
		fs.UpdatedAt = now()
		fs.Rev++
		markConflictResolved(c, field)

		s.appendAudit(c, model.AuditEvent{
			Action: model.ActionRollback, Field: field, Reviewer: reviewer,
			Version:   target.Version,
			FromValue: oldValue, ToValue: target.ToValue,
			FromSource: oldSource, ToSource: target.Version,
			RevBefore: oldRev, RevAfter: fs.Rev,
			Note: "回退到审计记录 " + targetEventID,
		})
		return nil
	})
}

// markConflictResolved 在新决策落地时，自动解决该字段未处理的冲突。
func markConflictResolved(c *model.Candidate, field string) {
	for i := range c.Conflicts {
		conf := &c.Conflicts[i]
		if conf.Field == field && !conf.Resolved {
			conf.Resolved = true
			conf.ResolvedAt = now()
		}
	}
}
