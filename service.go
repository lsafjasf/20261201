package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

type AppError struct {
	Status  int
	Code    string
	Message string
}

func (e *AppError) Error() string { return e.Message }

func newAppError(status int, code, message string) *AppError {
	return &AppError{Status: status, Code: code, Message: message}
}

func asAppError(err error) *AppError {
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr
	}
	return newAppError(500, "internal_error", "服务暂时不可用，请稍后重试")
}

type Service struct {
	store *Store
	model *MockModel
}

func NewService(store *Store, model *MockModel) *Service {
	return &Service{store: store, model: model}
}

func (s *Service) TicketState(ticketID string) (*StateResponse, error) {
	data := s.store.Read()
	ticket, draft, err := findTicketAndDraft(data, ticketID)
	if err != nil {
		return nil, err
	}
	return buildStateResponse(data, ticket, draft), nil
}

func buildStateResponse(data *Data, ticket *Ticket, draft *Draft) *StateResponse {
	work := buildWorkView(data, draft, ticket.ID)
	snapshots := data.Snapshots[ticket.ID]
	snapshotCopy := make([]*Snapshot, len(snapshots))
	copy(snapshotCopy, snapshots)
	return &StateResponse{
		Ticket:    ticket,
		Work:      work,
		Snapshots: snapshotCopy,
		Agents:    data.Agents,
		Model:     sModelInfo(),
	}
}

func sModelInfo() ModelInfo {
	return ModelInfo{Name: "Relay Copilot Mock", Version: "relay-mock-copilot-v1", LatencyMS: 180, Local: true}
}

func buildWorkView(data *Data, draft *Draft, ticketID string) *WorkView {
	view := &WorkView{
		TicketID:  ticketID,
		Revision:  draft.Revision,
		Fields:    map[string]*ActiveField{},
		Conflicts: []*ConflictView{},
		UpdatedAt: draft.UpdatedAt,
	}

	for _, field := range fieldOrder {
		state := draft.Fields[field]
		if state == nil {
			continue
		}
		active := findVersion(state, state.ActiveVersionID)
		if active == nil {
			continue
		}
		history := make([]*FieldVersion, len(state.Versions))
		copy(history, state.Versions)
		view.Fields[field] = &ActiveField{
			Field: field, Value: active.Value, VersionID: active.ID, Version: active.Number,
			Source: active.Source, Author: active.Author, UpdatedAt: active.CreatedAt,
			History: history,
		}
	}

	for _, conflict := range draft.Conflicts {
		conflictView := buildConflictView(draft, conflict)
		if conflictView == nil {
			continue
		}
		view.Conflicts = append(view.Conflicts, conflictView)
		if conflict.Status == "open" {
			view.OpenConflicts++
			if active := view.Fields[conflict.Field]; active != nil {
				active.OpenConflict = conflictView
			}
		}
	}

	for _, snapshot := range data.Snapshots[ticketID] {
		if snapshot.Status == "pending" || snapshot.Status == "failed" {
			view.PendingSends++
		}
	}
	return view
}

func buildConflictView(draft *Draft, conflict *Conflict) *ConflictView {
	state := draft.Fields[conflict.Field]
	if state == nil {
		return nil
	}
	base := findVersion(state, conflict.BaseVersionID)
	current := findVersion(state, conflict.ActiveVersionID)
	incoming := findVersion(state, conflict.IncomingVersionID)
	if current == nil || incoming == nil {
		return nil
	}
	return &ConflictView{
		ID: conflict.ID, Field: conflict.Field, Status: conflict.Status,
		Base: base, Current: current, Incoming: incoming,
		CreatedBy: conflict.CreatedBy, CreatedAt: conflict.CreatedAt,
		ResolvedVersionID: conflict.ResolvedVersionID,
	}
}

func findTicketAndDraft(data *Data, ticketID string) (*Ticket, *Draft, error) {
	var ticket *Ticket
	for _, candidate := range data.Tickets {
		if candidate.ID == ticketID {
			ticket = candidate
			break
		}
	}
	if ticket == nil {
		return nil, nil, newAppError(404, "ticket_not_found", "工单不存在")
	}
	draft := data.Drafts[ticketID]
	if draft == nil {
		return nil, nil, newAppError(404, "draft_not_found", "工单草稿不存在")
	}
	return ticket, draft, nil
}

func findVersion(state *FieldState, versionID string) *FieldVersion {
	for _, version := range state.Versions {
		if version.ID == versionID {
			return version
		}
	}
	return nil
}

func activeVersion(state *FieldState) *FieldVersion {
	return findVersion(state, state.ActiveVersionID)
}

func findAgent(data *Data, actorID string) (Agent, error) {
	for _, agent := range data.Agents {
		if agent.ID == actorID {
			return agent, nil
		}
	}
	return Agent{}, newAppError(400, "invalid_actor", "请选择有效的客服身份")
}

func validateField(field string) error {
	for _, allowed := range fieldOrder {
		if field == allowed {
			return nil
		}
	}
	return newAppError(400, "invalid_field", "不支持的字段")
}

func newVersionID(field string, number int) string {
	return fmt.Sprintf("%s-v%d-%s", field, number, randomHex(3))
}

func newResourceID(prefix string) string {
	return prefix + "-" + randomHex(6)
}

func randomHex(bytes int) string {
	buf := make([]byte, bytes)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

func appendVersion(state *FieldState, version *FieldVersion) {
	state.Versions = append(state.Versions, version)
}

func hasOpenConflict(draft *Draft, field string) *Conflict {
	for _, conflict := range draft.Conflicts {
		if conflict.Field == field && conflict.Status == "open" {
			return conflict
		}
	}
	return nil
}

func cleanMutationID(value string) string {
	return strings.TrimSpace(value)
}

func nowUTC() time.Time { return time.Now().UTC() }
