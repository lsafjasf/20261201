package engine

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"followup/internal/models"
	"followup/internal/store"
)

// AcceptInput 采纳候选动作时的请求参数。
type AcceptInput struct {
	ScheduledAt *time.Time
	Note        string
}

// Accept 采纳候选：创建任务并保存依据快照，同时把候选置为 accepted。
func (e *Engine) Accept(suggestionID string, in AcceptInput) (models.Task, error) {
	now := e.now()
	var created models.Task
	err := e.store.Mutate(func(d *models.StoreData) error {
		sugIdx := indexSuggestion(d.Suggestions, suggestionID)
		if sugIdx < 0 {
			return store.ErrNotFound
		}
		sug := d.Suggestions[sugIdx]
		if sug.Status != models.SuggestionPending {
			return fmt.Errorf("%w: 候选动作 %s 当前状态为 %s，不能重复采纳", ErrInvalidState, suggestionID, sug.Status)
		}

		spec := specByType(sug.Type)
		scheduled := in.ScheduledAt
		if scheduled == nil {
			slot := findFreeSlot(now, spec.Minutes, d.CalendarEvents, d.Tasks)
			scheduled = slot
		}

		task := models.Task{
			ID:           store.NextID("task", taskIDs(d.Tasks)),
			CustomerID:   sug.CustomerID,
			SuggestionID: sug.ID,
			Type:         sug.Type,
			Title:        sug.Title,
			Status:       models.TaskNotStarted,
			Reason:       strings.TrimSpace(in.Note),
			Basis:        append([]models.Basis(nil), sug.Basis...),
			ScheduledAt:  scheduled,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		if task.Reason == "" {
			task.Reason = sug.Reason
		}
		d.Tasks = append(d.Tasks, task)

		d.Suggestions[sugIdx].Status = models.SuggestionAccepted
		created = task
		return nil
	})
	return created, err
}

// Dismiss 忽略不适用的候选动作并记录原因。
func (e *Engine) Dismiss(suggestionID, reason string) error {
	if strings.TrimSpace(reason) == "" {
		return errors.New("忽略原因不能为空")
	}
	return e.store.Mutate(func(d *models.StoreData) error {
		idx := indexSuggestion(d.Suggestions, suggestionID)
		if idx < 0 {
			return store.ErrNotFound
		}
		if d.Suggestions[idx].Status != models.SuggestionPending {
			return fmt.Errorf("%w: 候选动作 %s 当前状态为 %s，无法忽略", ErrInvalidState, suggestionID, d.Suggestions[idx].Status)
		}
		d.Suggestions[idx].Status = models.SuggestionDismissed
		d.Suggestions[idx].DismissReason = strings.TrimSpace(reason)
		return nil
	})
}

// Revoke 撤销未开始的任务（例如客户状态变化后）。返回撤销后的任务。
func (e *Engine) Revoke(taskID, reason string) (models.Task, error) {
	if strings.TrimSpace(reason) == "" {
		return models.Task{}, errors.New("撤销原因不能为空")
	}
	now := e.now()
	var updated models.Task
	err := e.store.Mutate(func(d *models.StoreData) error {
		idx := indexTask(d.Tasks, taskID)
		if idx < 0 {
			return store.ErrNotFound
		}
		task := d.Tasks[idx]
		if task.Status != models.TaskNotStarted {
			return fmt.Errorf("%w: 任务 %s 状态为 %s，仅未开始（not_started）的任务可撤销",
				ErrNotRevocable, taskID, task.Status)
		}
		d.Tasks[idx].Status = models.TaskCanceled
		d.Tasks[idx].Reason = appendReason(task.Reason, "撤销："+strings.TrimSpace(reason))
		d.Tasks[idx].UpdatedAt = now

		// 来源候选回退为已忽略并记录撤销原因，保持候选与任务生命周期一致。
		if task.SuggestionID != "" {
			if sugIdx := indexSuggestion(d.Suggestions, task.SuggestionID); sugIdx >= 0 {
				d.Suggestions[sugIdx].Status = models.SuggestionDismissed
				d.Suggestions[sugIdx].DismissReason = "任务撤销：" + strings.TrimSpace(reason)
			}
		}
		updated = d.Tasks[idx]
		return nil
	})
	return updated, err
}

// UpdateTaskStatus 更新任务执行状态（开始/完成）。
func (e *Engine) UpdateTaskStatus(taskID, status string) (models.Task, error) {
	now := e.now()
	var updated models.Task
	err := e.store.Mutate(func(d *models.StoreData) error {
		idx := indexTask(d.Tasks, taskID)
		if idx < 0 {
			return store.ErrNotFound
		}
		switch status {
		case models.TaskInProgress, models.TaskDone, models.TaskNotStarted:
		default:
			return fmt.Errorf("%w: 不支持的任务状态 %s", ErrInvalidState, status)
		}
		d.Tasks[idx].Status = status
		d.Tasks[idx].UpdatedAt = now
		updated = d.Tasks[idx]
		return nil
	})
	return updated, err
}

// ChangeCustomerStatus 变更客户状态并记录历史；返回最新客户信息。
func (e *Engine) ChangeCustomerStatus(customerID, status string) (models.Customer, error) {
	now := e.now()
	var updated models.Customer
	err := e.store.Mutate(func(d *models.StoreData) error {
		idx := -1
		for i, customer := range d.Customers {
			if customer.ID == customerID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return store.ErrNotFound
		}
		switch status {
		case models.StatusActive, models.StatusPaused, models.StatusChurned, models.StatusConverted:
		default:
			return fmt.Errorf("%w: 不支持的客户状态 %s", ErrInvalidState, status)
		}
		previous := d.Customers[idx].Status
		if previous == status {
			return fmt.Errorf("%w: 客户 %s 已经是 %s 状态", ErrInvalidState, customerID, status)
		}
		d.Customers[idx].Status = status
		d.Customers[idx].UpdatedAt = now
		d.StatusChanges = append(d.StatusChanges, models.StatusChange{
			CustomerID: customerID,
			From:       previous,
			To:         status,
			At:         now,
		})
		updated = d.Customers[idx]
		return nil
	})
	return updated, err
}

func indexSuggestion(list []models.Suggestion, id string) int {
	for i := range list {
		if list[i].ID == id {
			return i
		}
	}
	return -1
}

func indexTask(list []models.Task, id string) int {
	for i := range list {
		if list[i].ID == id {
			return i
		}
	}
	return -1
}

func appendReason(previous, addition string) string {
	if previous == "" {
		return addition
	}
	return previous + "；" + addition
}
