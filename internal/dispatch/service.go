package dispatch

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"ticketdispatch/internal/assignment"
	"ticketdispatch/internal/domain"
	"ticketdispatch/internal/store"
)

type Service struct {
	store *store.Store
	now   func() time.Time
}

type AssignRequest struct {
	TeamID          string `json:"teamId"`
	QueueID         string `json:"queueId"`
	Mode            string `json:"mode"`
	Reason          string `json:"reason"`
	AssignedBy      string `json:"assignedBy"`
	SimulateFailure bool   `json:"simulateFailure"`
}

type AssignResult struct {
	Ticket      domain.Ticket           `json:"ticket"`
	Assessment  domain.Assessment       `json:"assessment"`
	Record      domain.AssignmentRecord `json:"record"`
	RolledBack  bool                    `json:"rolledBack"`
	FailureNote string                  `json:"failureNote,omitempty"`
}

type StatusRequest struct {
	Status string `json:"status"`
	Note   string `json:"note"`
	By     string `json:"by"`
}

type StatusResult struct {
	Ticket     domain.Ticket     `json:"ticket"`
	Assessment domain.Assessment `json:"assessment"`
	Released   bool              `json:"released"`
	Valid      bool              `json:"valid"`
}

type ServiceError struct {
	Code       string
	Message    string
	Assessment *domain.Assessment
	Result     *AssignResult
}

func (e *ServiceError) Error() string {
	return e.Message
}

func New(s *store.Store) *Service {
	return &Service{store: s, now: time.Now}
}

func (s *Service) Snapshot() store.State {
	return s.store.Snapshot()
}

func (s *Service) Ticket(id string) (domain.Ticket, bool) {
	state := s.store.Snapshot()
	for _, ticket := range state.Tickets {
		if ticket.ID == id {
			return ticket, true
		}
	}
	return domain.Ticket{}, false
}

func (s *Service) Candidates(ticketID string) (domain.Ticket, domain.Assessment, error) {
	state := s.store.Snapshot()
	index := findTicketIndex(state.Tickets, ticketID)
	if index < 0 {
		return domain.Ticket{}, domain.Assessment{}, notFound(ticketID)
	}
	ticket := state.Tickets[index]
	return ticket, assignment.Evaluate(state.Teams, ticket, s.now()), nil
}

func (s *Service) Assign(ticketID string, req AssignRequest) (*AssignResult, error) {
	now := s.now().UTC()
	mode := cleanText(req.Mode)
	if mode != domain.ModeAuto && mode != domain.ModeManual {
		return nil, invalid("分派模式必须为 auto 或 manual")
	}

	var result *AssignResult
	_, err := s.store.Update(func(state *store.State) error {
		index := findTicketIndex(state.Tickets, ticketID)
		if index < 0 {
			return notFound(ticketID)
		}
		ticket := &state.Tickets[index]
		if !ticket.IsActive() {
			return &ServiceError{
				Code:    "ticket_inactive",
				Message: "已解决或关闭的工单不能分派，请先重新打开",
			}
		}

		assessment := assignment.Evaluate(state.Teams, *ticket, now)
		var candidate domain.Candidate
		var found bool
		if mode == domain.ModeAuto {
			for _, item := range assessment.Candidates {
				if item.Eligible && item.Recommended {
					candidate, found = item, true
					break
				}
			}
			if !found {
				for _, item := range assessment.Candidates {
					if item.IsCurrent && item.Eligible {
						return &ServiceError{
							Code:       "current_is_optimal",
							Message:    "当前队列仍满足条件且为综合最优，无需自动改派；如需调整请使用人工改派",
							Assessment: &assessment,
						}
					}
				}
				return &ServiceError{
					Code:       "no_eligible_team",
					Message:    "没有同时满足技能与容量的团队，自动分派已阻断",
					Assessment: &assessment,
				}
			}
		} else {
			candidate, found = assignment.FindCandidate(assessment, req.TeamID, req.QueueID)
			if !found {
				return &ServiceError{
					Code:       "candidate_not_found",
					Message:    "指定团队或队列不在候选列表中",
					Assessment: &assessment,
				}
			}
		}

		if candidate.IsCurrent {
			return &ServiceError{
				Code:       "already_assigned",
				Message:    "工单已在该队列中，无需重复分派",
				Assessment: &assessment,
			}
		}
		if !candidate.Eligible {
			message := "候选团队不满足分派条件"
			if len(candidate.Conflicts) > 0 {
				message = candidate.Conflicts[0]
			}
			return &ServiceError{
				Code:       "candidate_blocked",
				Message:    message,
				Assessment: &assessment,
			}
		}

		reason := cleanText(req.Reason)
		if mode == domain.ModeManual && reason == "" {
			return &ServiceError{
				Code:       "reason_required",
				Message:    "人工分派或改派必须填写原因",
				Assessment: &assessment,
			}
		}
		if reason == "" {
			reason = fmt.Sprintf("自动分派：技能覆盖 %d%%，队列余量 %d/%d，负载率 %d%%",
				candidate.SkillCoverage, candidate.Load, candidate.Capacity, candidate.LoadPercent)
		}

		originalTicket := *ticket
		original := snapshotTicket(*ticket)
		fromTeamID, fromQueueID := ticket.AssignedTeamID, ticket.AssignedQueueID
		record := domain.AssignmentRecord{
			ID:          newID("ASG"),
			TicketID:    ticket.ID,
			FromTeamID:  fromTeamID,
			FromQueueID: fromQueueID,
			ToTeamID:    candidate.TeamID,
			ToQueueID:   candidate.QueueID,
			Mode:        mode,
			Reason:      reason,
			Status:      domain.RecordPending,
			Original:    original,
			CreatedAt:   now,
		}

		assignedBy := cleanText(req.AssignedBy)
		if assignedBy == "" {
			if mode == domain.ModeAuto {
				assignedBy = "分派引擎"
			} else {
				assignedBy = "当前客服"
			}
		}

		_, targetQueue, ok := assignment.FindQueue(state.Teams, candidate.TeamID, candidate.QueueID)
		if !ok {
			return &ServiceError{Code: "candidate_not_found", Message: "目标队列不存在"}
		}
		if targetQueue.Load >= targetQueue.Capacity || targetQueue.Status != domain.QueueOpen {
			return &ServiceError{
				Code:       "capacity_changed",
				Message:    "目标队列容量在提交时发生变化，分派已阻断，请重新校验",
				Assessment: &assessment,
			}
		}

		sourceDecremented := false
		if ticket.HoldsQueueSlot() {
			if _, sourceQueue, sourceOK := assignment.FindQueue(state.Teams, fromTeamID, fromQueueID); sourceOK && sourceQueue.Load > 0 {
				sourceQueue.Load--
				sourceDecremented = true
			}
		}
		targetQueue.Load++

		ticket.AssignedTeamID = candidate.TeamID
		ticket.AssignedQueueID = candidate.QueueID
		ticket.Assignment = &domain.Assignment{
			Mode:       mode,
			AssignedBy: assignedBy,
			Reason:     reason,
			AssignedAt: now,
		}
		if ticket.Status == domain.StatusNew || ticket.Status == domain.StatusReopened {
			ticket.Status = domain.StatusAssigned
		}
		ticket.RevalidationNote = ""
		ticket.Version++
		ticket.UpdatedAt = now
		assessment.Status = domain.AssessmentAssigned
		assessment.Message = fmt.Sprintf("已分派至 %s · %s", candidate.TeamName, candidate.QueueName)
		assessment.SelectedTeam = candidate.TeamID
		assessment.SelectedQueue = candidate.QueueID
		ticket.LastAssessment = &assessment

		if req.SimulateFailure {
			targetQueue.Load--
			if sourceDecremented {
				if _, sourceQueue, sourceOK := assignment.FindQueue(state.Teams, fromTeamID, fromQueueID); sourceOK {
					sourceQueue.Load++
				}
			}
			restored := originalTicket
			restored.UpdatedAt = now
			restored.RevalidationNote = "目标队列执行失败，已原子回退到原队列；原分派记录已保留。"
			if fromQueueID == "" {
				restored.RevalidationNote = "目标队列执行失败，已回退为待分派；本次失败记录已保留。"
			}
			*ticket = restored
			rolledAt := now
			record.Status = domain.RecordRolledBack
			record.FailureReason = "模拟执行失败：目标队列未确认接收"
			record.RolledBackAt = &rolledAt
			state.History.Assignments = append(state.History.Assignments, record)
			state.History.Events = append(state.History.Events, domain.AuditEvent{
				ID:       newID("EVT"),
				TicketID: ticket.ID,
				Kind:     "rollback",
				Summary:  "分派执行失败，已回退到原队列",
				Detail:   record.FailureReason,
				At:       now,
			})
			result = &AssignResult{
				Ticket:      *ticket,
				Assessment:  assessment,
				Record:      record,
				RolledBack:  true,
				FailureNote: record.FailureReason,
			}
			return nil
		}

		record.Status = domain.RecordSucceeded
		state.History.Assignments = append(state.History.Assignments, record)
		state.History.Events = append(state.History.Events, domain.AuditEvent{
			ID:       newID("EVT"),
			TicketID: ticket.ID,
			Kind:     "assigned",
			Summary:  fmt.Sprintf("工单已分派至 %s", candidate.TeamName),
			Detail:   reason,
			At:       now,
		})
		result = &AssignResult{
			Ticket:     *ticket,
			Assessment: assessment,
			Record:     record,
		}
		return nil
	})
	if err != nil {
		return result, err
	}
	if result != nil && result.RolledBack {
		return result, &ServiceError{
			Code:       "dispatch_failed",
			Message:    "目标队列执行失败，分派已回滚到原队列",
			Assessment: &result.Assessment,
			Result:     result,
		}
	}
	return result, nil
}

func snapshotTicket(ticket domain.Ticket) domain.TicketSnapshot {
	return domain.TicketSnapshot{
		Status:          ticket.Status,
		AssignedTeamID:  ticket.AssignedTeamID,
		AssignedQueueID: ticket.AssignedQueueID,
		Assignment:      ticket.Assignment,
		UpdatedAt:       ticket.UpdatedAt,
		Version:         ticket.Version,
	}
}

func (s *Service) UpdateStatus(ticketID string, req StatusRequest) (StatusResult, error) {
	now := s.now().UTC()
	status := cleanText(req.Status)
	if !validStatus(status) {
		return StatusResult{}, invalid("未知的工单状态")
	}

	var output StatusResult
	_, err := s.store.Update(func(state *store.State) error {
		index := findTicketIndex(state.Tickets, ticketID)
		if index < 0 {
			return notFound(ticketID)
		}
		ticket := &state.Tickets[index]
		oldStatus := ticket.Status
		holdsBefore := ticket.HoldsQueueSlot()
		fromQueueID := ticket.AssignedQueueID
		ticket.Status = status

		if status == domain.StatusResolved || status == domain.StatusClosed {
			if holdsBefore {
				if _, queue, ok := assignment.FindQueue(state.Teams, ticket.AssignedTeamID, fromQueueID); ok && queue.Load > 0 {
					queue.Load--
				}
				ticket.AssignedTeamID = ""
				ticket.AssignedQueueID = ""
				ticket.Assignment = nil
				output.Released = true
			}
			ticket.RevalidationNote = "工单已结束，队列名额已释放。"
			ticket.LastAssessment = nil
			output.Valid = true
		} else {
			assessment := assignment.Evaluate(state.Teams, *ticket, now)
			output.Assessment = assessment
			output.Valid = true
			if ticket.AssignedQueueID != "" {
				current, found := assignment.FindCandidate(assessment, ticket.AssignedTeamID, ticket.AssignedQueueID)
				if !found || !current.Eligible {
					output.Valid = false
					message := "重新校验未通过：当前队列已不满足技能、状态或容量条件，请尽快改派。"
					if found && len(current.Conflicts) > 0 {
						message = "重新校验未通过：" + current.Conflicts[0] + "；请尽快改派。"
					}
					ticket.RevalidationNote = message
					assessment.Status = domain.AssessmentBlocked
					assessment.Message = message
				} else {
					ticket.RevalidationNote = fmt.Sprintf(
						"重新校验通过：%s 仍有 %d 个余量，当前负载率 %d%%。",
						current.TeamName, current.Headroom, current.LoadPercent,
					)
					assessment.Status = domain.AssessmentAssigned
					assessment.Message = ticket.RevalidationNote
					assessment.SelectedTeam = ticket.AssignedTeamID
					assessment.SelectedQueue = ticket.AssignedQueueID
				}
			} else {
				ticket.RevalidationNote = "状态变更后工单尚未承接，请选择候选团队。"
				if assessment.Status == domain.AssessmentBlocked {
					ticket.RevalidationNote = assessment.Message
					output.Valid = false
				}
			}
			ticket.LastAssessment = &assessment
			output.Assessment = assessment
		}

		ticket.Version++
		ticket.UpdatedAt = now
		detail := ticket.RevalidationNote
		if cleanText(req.Note) != "" {
			detail = cleanText(req.Note) + "；" + detail
		}
		state.History.Events = append(state.History.Events, domain.AuditEvent{
			ID:       newID("EVT"),
			TicketID: ticket.ID,
			Kind:     "status",
			Summary:  fmt.Sprintf("状态由 %s 变更为 %s", statusLabel(oldStatus), statusLabel(status)),
			Detail:   detail,
			At:       now,
		})
		output.Ticket = *ticket
		return nil
	})
	if err != nil {
		return StatusResult{}, err
	}
	return output, nil
}

func (s *Service) Revalidate(ticketID, by string) (StatusResult, error) {
	now := s.now().UTC()
	var output StatusResult
	_, err := s.store.Update(func(state *store.State) error {
		index := findTicketIndex(state.Tickets, ticketID)
		if index < 0 {
			return notFound(ticketID)
		}
		ticket := &state.Tickets[index]
		assessment := assignment.Evaluate(state.Teams, *ticket, now)
		output.Valid = true

		if !ticket.IsActive() {
			output.Valid = false
			ticket.RevalidationNote = "当前工单已结束，无需分派校验。"
		} else if ticket.AssignedQueueID != "" {
			current, found := assignment.FindCandidate(assessment, ticket.AssignedTeamID, ticket.AssignedQueueID)
			if !found || !current.Eligible {
				output.Valid = false
				message := "重新校验未通过：当前队列已不满足技能、状态或容量条件，请尽快改派。"
				if found && len(current.Conflicts) > 0 {
					message = "重新校验未通过：" + current.Conflicts[0] + "；请尽快改派。"
				}
				ticket.RevalidationNote = message
				assessment.Status = domain.AssessmentBlocked
				assessment.Message = message
			} else {
				ticket.RevalidationNote = fmt.Sprintf(
					"重新校验通过：%s 仍有 %d 个余量，当前负载率 %d%%。",
					current.TeamName, current.Headroom, current.LoadPercent,
				)
				assessment.Status = domain.AssessmentAssigned
				assessment.Message = ticket.RevalidationNote
				assessment.SelectedTeam = ticket.AssignedTeamID
				assessment.SelectedQueue = ticket.AssignedQueueID
			}
		} else if assessment.Status == domain.AssessmentBlocked {
			output.Valid = false
			ticket.RevalidationNote = assessment.Message
		} else {
			ticket.RevalidationNote = "校验完成：尚无承接队列，可执行自动或人工分派。"
		}

		ticket.LastAssessment = &assessment
		ticket.Version++
		ticket.UpdatedAt = now
		operator := cleanText(by)
		if operator == "" {
			operator = "当前客服"
		}
		state.History.Events = append(state.History.Events, domain.AuditEvent{
			ID:       newID("EVT"),
			TicketID: ticket.ID,
			Kind:     "revalidation",
			Summary:  "重新校验分派条件",
			Detail:   fmt.Sprintf("%s 执行：%s", operator, ticket.RevalidationNote),
			At:       now,
		})
		output.Ticket = *ticket
		output.Assessment = assessment
		return nil
	})
	if err != nil {
		return StatusResult{}, err
	}
	return output, nil
}

func validStatus(status string) bool {
	switch status {
	case domain.StatusNew, domain.StatusAssigned, domain.StatusInProgress,
		domain.StatusWaiting, domain.StatusResolved, domain.StatusClosed, domain.StatusReopened:
		return true
	default:
		return false
	}
}

func statusLabel(status string) string {
	labels := map[string]string{
		domain.StatusNew:        "待分派",
		domain.StatusAssigned:   "已分派",
		domain.StatusInProgress: "处理中",
		domain.StatusWaiting:    "等待客户",
		domain.StatusResolved:   "已解决",
		domain.StatusClosed:     "已关闭",
		domain.StatusReopened:   "已重开",
	}
	if label, ok := labels[status]; ok {
		return label
	}
	return status
}

func (s *Service) History(ticketID string) (domain.History, error) {
	state := s.store.Snapshot()
	if findTicketIndex(state.Tickets, ticketID) < 0 {
		return domain.History{}, notFound(ticketID)
	}
	history := domain.History{}
	for _, record := range state.History.Assignments {
		if record.TicketID == ticketID {
			history.Assignments = append(history.Assignments, record)
		}
	}
	for _, event := range state.History.Events {
		if event.TicketID == ticketID {
			history.Events = append(history.Events, event)
		}
	}
	return history, nil
}

func findTicketIndex(tickets []domain.Ticket, id string) int {
	for i := range tickets {
		if tickets[i].ID == id {
			return i
		}
	}
	return -1
}

func notFound(ticketID string) *ServiceError {
	return &ServiceError{
		Code:    "ticket_not_found",
		Message: fmt.Sprintf("工单 %s 不存在", ticketID),
	}
}

func invalid(message string) *ServiceError {
	return &ServiceError{Code: "invalid_request", Message: message}
}

func newID(prefix string) string {
	bytes := make([]byte, 5)
	if _, err := rand.Read(bytes); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(bytes)
}

func cleanText(value string) string {
	return strings.TrimSpace(value)
}
