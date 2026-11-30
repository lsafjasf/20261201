package assistant

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"eventprep/internal/domain"
	"eventprep/internal/store"
)

var ErrNotFound = store.ErrNotFound

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

type ConflictError struct {
	Message string
}

func (e *ConflictError) Error() string { return e.Message }

type Service struct {
	mu        sync.Mutex
	store     *store.Store
	rooms     []domain.Room
	materials []domain.MaterialSpec
	now       func() time.Time
}

func NewService(runStore *store.Store, rooms []domain.Room, materials []domain.MaterialSpec) *Service {
	return &Service{
		store:     runStore,
		rooms:     rooms,
		materials: materials,
		now:       time.Now,
	}
}

func (s *Service) CreateRun(input domain.PlanInput) (*domain.Run, error) {
	input.Theme = strings.TrimSpace(input.Theme)
	if err := validateInput(input); err != nil {
		return nil, err
	}
	plan := generatePlan(input)

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	run := &domain.Run{
		ID:        newID("run"),
		Status:    domain.RunPlanning,
		Input:     input,
		Plan:      plan,
		CreatedAt: now,
		UpdatedAt: now,
		Steps: []*domain.Step{
			{
				Key:         "room_search",
				Label:       "查询会议室",
				Tool:        "room_search",
				Description: "根据人数、布局和日期检索可用会议室",
				Status:      domain.StepPending,
			},
			{
				Key:         "materials",
				Label:       "生成物料清单",
				Tool:        "build_materials",
				Description: "按主题风格、人数与物料预算生成清单",
				Status:      domain.StepPending,
			},
			{
				Key:                  "schedule",
				Label:                "创建日程",
				Tool:                 "calendar_create",
				Description:          "确认后写入本地 Mock 日历",
				Status:               domain.StepAwaitingConfirmation,
				RequiresConfirmation: true,
			},
		},
		ToolCalls: []domain.ToolCall{},
		Audit:     []domain.AuditEvent{},
	}
	run.Step("schedule").Input = schedulePayload(run)
	addAudit(run, now, "run.created", "已创建筹备任务", fmt.Sprintf("主题「%s」，日期 %s，预算 ¥%d。", input.Theme, input.Date, input.Budget), "", nil)
	addAudit(run, now, "model.completed", "本地 Mock 模型生成计划", fmt.Sprintf("生成「%s」方案，预计 %d 人、%d 分钟。", plan.Style, plan.Attendees, plan.DurationMinutes), "", map[string]any{
		"model":      "eventprep-local-mock-v1",
		"input":      input,
		"plan_title": plan.Title,
		"style":      plan.Style,
		"attendees":  plan.Attendees,
		"duration":   plan.DurationMinutes,
		"no_network": true,
	})
	if err := s.persist(run); err != nil {
		return nil, err
	}

	roomStep := run.Step("room_search")
	s.executeStep(run, roomStep, map[string]any{
		"date":      input.Date,
		"capacity":  plan.Attendees,
		"layout":    plan.RoomRequirements.Layout,
		"equipment": plan.RoomRequirements.Equipment,
	})
	refreshStatus(run)
	setScheduleInput(run)
	if err := s.persist(run); err != nil {
		return nil, err
	}

	materialsStep := run.Step("materials")
	s.executeStep(run, materialsStep, map[string]any{
		"theme":     input.Theme,
		"attendees": plan.Attendees,
		"budget":    input.Budget,
		"tone":      plan.Tone,
	})
	refreshStatus(run)
	setScheduleInput(run)
	if err := s.persist(run); err != nil {
		return nil, err
	}
	return run, nil
}

func (s *Service) GetRun(id string) (*domain.Run, error) {
	return s.store.Get(id)
}

func (s *Service) ListRuns() ([]*domain.Run, error) {
	return s.store.List()
}

func (s *Service) ConfirmRun(id string) (*domain.Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	run, err := s.store.Get(id)
	if err != nil {
		return nil, err
	}
	if !run.ReadyToConfirm() {
		return nil, &ConflictError{Message: "当前任务尚不满足确认条件，请先完成会议室与物料步骤"}
	}

	now := s.now()
	confirmed := now
	run.ConfirmedAt = &confirmed
	addAudit(run, now, "action.confirmed", "用户确认创建日程", "确认待执行动作后，开始调用本地日历 Mock 工具。", "schedule", run.Step("schedule").Input)

	scheduleStep := run.Step("schedule")
	s.executeStep(run, scheduleStep, scheduleStep.Input)
	refreshStatus(run)
	run.UpdatedAt = s.now()
	if run.Schedule != nil {
		addAudit(run, run.UpdatedAt, "run.completed", "日程创建完成", fmt.Sprintf("日程 %s 已写入「%s」。", run.Schedule.ID, run.Schedule.Calendar), "schedule", run.Schedule)
	}
	if err := s.persist(run); err != nil {
		return nil, err
	}
	return run, nil
}

func (s *Service) RetryStep(id, key string) (*domain.Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	run, err := s.store.Get(id)
	if err != nil {
		return nil, err
	}
	step := run.Step(key)
	if step == nil {
		return nil, &ValidationError{Message: "未知的步骤"}
	}
	if run.Status == domain.RunCompleted {
		return nil, &ConflictError{Message: "任务已经完成，无需重试"}
	}
	if step.Status != domain.StepFailed {
		return nil, &ConflictError{Message: "只有失败的步骤可以重试"}
	}
	if step.Key == "schedule" && run.ConfirmedAt == nil {
		return nil, &ConflictError{Message: "请先确认待执行动作，再重试创建日程"}
	}

	step.Error = ""
	step.CompletedAt = nil
	switch step.Key {
	case "room_search":
		s.executeStep(run, step, map[string]any{
			"date":      run.Input.Date,
			"capacity":  run.Plan.Attendees,
			"layout":    run.Plan.RoomRequirements.Layout,
			"equipment": run.Plan.RoomRequirements.Equipment,
		})
	case "materials":
		s.executeStep(run, step, map[string]any{
			"theme":     run.Input.Theme,
			"attendees": run.Plan.Attendees,
			"budget":    run.Input.Budget,
			"tone":      run.Plan.Tone,
		})
	case "schedule":
		s.executeStep(run, step, step.Input)
	default:
		return nil, &ValidationError{Message: "该步骤不支持重试"}
	}
	refreshStatus(run)
	setScheduleInput(run)
	run.UpdatedAt = s.now()
	if run.Schedule != nil && run.Step("schedule").Status == domain.StepSucceeded {
		addAudit(run, run.UpdatedAt, "run.completed", "日程创建完成", fmt.Sprintf("日程 %s 已写入「%s」。", run.Schedule.ID, run.Schedule.Calendar), "schedule", run.Schedule)
	}
	if err := s.persist(run); err != nil {
		return nil, err
	}
	return run, nil
}

func (s *Service) executeStep(run *domain.Run, step *domain.Step, input any) {
	started := s.now()
	step.Attempts++
	step.Status = domain.StepRunning
	step.StartedAt = &started
	step.CompletedAt = nil
	step.Error = ""
	step.Input = input
	run.Status = domain.RunRunning
	run.UpdatedAt = started
	addAudit(run, started, "tool.started", "开始调用 "+step.Tool, fmt.Sprintf("第 %d 次尝试 · %s", step.Attempts, step.Label), step.Key, input)

	var (
		output  any
		summary string
		runErr  error
	)
	switch step.Key {
	case "room_search":
		var result domain.RoomSearchResult
		result, runErr = searchRooms(s.rooms, run.Plan.RoomRequirements)
		if runErr == nil {
			output = result
			run.Plan.Room = &result.Room
			summary = fmt.Sprintf("%s · 可容纳 %d 人 · ¥%d", result.Room.Name, result.Room.Capacity, result.Room.Price)
		}
	case "materials":
		if run.Input.SimulateFailure && step.Attempts == 1 {
			runErr = errors.New("模拟的物料工具超时，请重试该步骤")
			break
		}
		var result domain.MaterialResult
		result, runErr = buildMaterials(s.materials, run.Plan, run.Input.Budget)
		if runErr == nil {
			output = result
			summary = fmt.Sprintf("%d 项物料 · 合计 ¥%d", len(result.Items), result.Total)
		}
	case "schedule":
		var result domain.Schedule
		result, runErr = createSchedule(run, s.now())
		if runErr == nil {
			output = result
			run.Schedule = &result
			summary = fmt.Sprintf("%s 至 %s · %s", result.StartTime, result.EndTime, result.Location)
		}
	default:
		runErr = errors.New("未知的工具")
	}

	finished := s.now()
	if finished.Before(started) {
		finished = started
	}
	callStatus := domain.StepSucceeded
	if runErr != nil {
		callStatus = domain.StepFailed
		step.Status = domain.StepFailed
		step.Error = runErr.Error()
		addAudit(run, finished, "tool.failed", step.Tool+" 调用失败", runErr.Error(), step.Key, map[string]any{
			"attempt": step.Attempts,
			"error":   runErr.Error(),
		})
	} else {
		step.Status = domain.StepSucceeded
		step.Output = output
		step.ResultSummary = summary
		addAudit(run, finished, "tool.succeeded", step.Tool+" 调用成功", summary, step.Key, output)
	}
	step.CompletedAt = &finished
	run.ToolCalls = append(run.ToolCalls, domain.ToolCall{
		ID:         newID("call"),
		StepKey:    step.Key,
		Tool:       step.Tool,
		Attempt:    step.Attempts,
		Status:     callStatus,
		Input:      input,
		Output:     output,
		Error:      step.Error,
		StartedAt:  started,
		FinishedAt: finished,
		DurationMS: finished.Sub(started).Milliseconds(),
	})
	run.UpdatedAt = finished
}

func (s *Service) persist(run *domain.Run) error {
	if err := s.store.Upsert(run); err != nil {
		return fmt.Errorf("保存任务进度: %w", err)
	}
	return nil
}

func refreshStatus(run *domain.Run) {
	schedule := run.Step("schedule")
	room := run.Step("room_search")
	materials := run.Step("materials")
	switch {
	case schedule != nil && schedule.Status == domain.StepSucceeded:
		run.Status = domain.RunCompleted
	case hasFailedStep(run):
		run.Status = domain.RunActionRequired
	case room != nil && room.Status == domain.StepRunning:
		run.Status = domain.RunRunning
	case materials != nil && materials.Status == domain.StepRunning:
		run.Status = domain.RunRunning
	case room != nil && room.Status == domain.StepSucceeded &&
		materials != nil && materials.Status == domain.StepSucceeded &&
		schedule != nil && schedule.Status == domain.StepAwaitingConfirmation:
		run.Status = domain.RunAwaitingConfirmation
	default:
		run.Status = domain.RunRunning
	}
}

func hasFailedStep(run *domain.Run) bool {
	for _, step := range run.Steps {
		if step.Status == domain.StepFailed {
			return true
		}
	}
	return false
}

func setScheduleInput(run *domain.Run) {
	step := run.Step("schedule")
	if step == nil || step.Status != domain.StepAwaitingConfirmation {
		return
	}
	step.Input = schedulePayload(run)
}

func schedulePayload(run *domain.Run) map[string]any {
	payload := map[string]any{
		"title":            run.Plan.Title,
		"date":             run.Input.Date,
		"start_time":       run.Plan.StartTime,
		"duration_minutes": run.Plan.DurationMinutes,
		"attendees":        run.Plan.Attendees,
		"calendar":         "活动筹备日历（Mock）",
	}
	if run.Plan.Room != nil {
		payload["room"] = run.Plan.Room.Name
		payload["location"] = fmt.Sprintf("%s · %s", run.Plan.Room.Name, run.Plan.Room.Location)
	} else {
		payload["room"] = "待会议室步骤完成"
	}
	return payload
}

func addAudit(run *domain.Run, at time.Time, eventType, title, detail, stepKey string, data any) {
	run.Audit = append(run.Audit, domain.AuditEvent{
		ID:      newID("evt"),
		At:      at,
		Type:    eventType,
		Title:   title,
		Detail:  detail,
		StepKey: stepKey,
		Data:    data,
	})
}

func newID(prefix string) string {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err == nil {
		return prefix + "_" + hex.EncodeToString(buf)
	}
	return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
}

func validationError(message string) error {
	return &ValidationError{Message: message}
}
