package main

import "fmt"

type SendResult struct {
	Snapshot      *Snapshot `json:"snapshot"`
	AlreadySent   bool      `json:"alreadySent"`
	TicketReplyID string    `json:"ticketReplyId"`
}

func (s *Service) AcceptSnapshot(ticketID string, req AcceptSnapshotRequest) (*Snapshot, error) {
	mutationID := cleanMutationID(req.MutationID)
	var accepted *Snapshot
	err := s.store.Update(func(data *Data) error {
		_, draft, err := findTicketAndDraft(data, ticketID)
		if err != nil {
			return err
		}
		actor, err := findAgent(data, req.Actor)
		if err != nil {
			return err
		}
		if mutationID != "" {
			if existing, ok := data.Mutations[mutationID]; ok {
				if existing.Kind != "accept_snapshot" {
					return newAppError(409, "mutation_reused", "该操作标识已被其他操作使用")
				}
				accepted = findSnapshot(data.Snapshots[ticketID], existing.SnapshotID)
				if accepted == nil {
					return newAppError(409, "snapshot_missing", "操作对应的快照不存在")
				}
				return nil
			}
		}
		for _, conflict := range draft.Conflicts {
			if conflict.Status == "open" {
				return newAppError(409, "open_conflicts", "仍有字段冲突未处理，暂时不能生成发送快照")
			}
		}

		fields := map[string]SnapshotField{}
		for _, field := range fieldOrder {
			state := draft.Fields[field]
			if state == nil {
				return newAppError(500, "broken_draft", "字段状态异常")
			}
			version := activeVersion(state)
			if version == nil {
				return newAppError(500, "broken_draft", "字段版本状态异常")
			}
			fields[field] = SnapshotField{
				Field: field, VersionID: version.ID, VersionNumber: version.Number,
				Value: version.Value, Source: version.Source, Author: version.Author,
				CapturedAt: version.CreatedAt,
			}
		}

		if existing := findReusableSnapshot(data.Snapshots[ticketID], fields); existing != nil {
			accepted = existing
		} else {
			now := nowUTC()
			accepted = &Snapshot{
				ID: newResourceID("snap"), TicketID: ticketID, Status: "pending",
				Fields: fields, CreatedBy: actor, CreatedAt: now,
			}
			data.Snapshots[ticketID] = append(data.Snapshots[ticketID], accepted)
		}
		if mutationID != "" {
			data.Mutations[mutationID] = MutationRecord{
				ID: mutationID, TicketID: ticketID, Kind: "accept_snapshot",
				SnapshotID: accepted.ID, CreatedAt: nowUTC(),
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return accepted, nil
}

func findSnapshot(snapshots []*Snapshot, snapshotID string) *Snapshot {
	for _, snapshot := range snapshots {
		if snapshot.ID == snapshotID {
			return snapshot
		}
	}
	return nil
}

func findReusableSnapshot(snapshots []*Snapshot, fields map[string]SnapshotField) *Snapshot {
	for i := len(snapshots) - 1; i >= 0; i-- {
		snapshot := snapshots[i]
		if snapshot.Status != "pending" && snapshot.Status != "failed" {
			continue
		}
		matches := true
		for _, field := range fieldOrder {
			if snapshot.Fields[field].VersionID != fields[field].VersionID {
				matches = false
				break
			}
		}
		if matches {
			return snapshot
		}
	}
	return nil
}

func (s *Service) SendSnapshot(ticketID, snapshotID string, req SendSnapshotRequest) (*SendResult, error) {
	key := cleanMutationID(req.IdempotencyKey)
	if key != "" && key != snapshotID {
		return nil, newAppError(400, "invalid_idempotency_key", "幂等键与待发送快照不一致")
	}

	var result SendResult
	err := s.store.Update(func(data *Data) error {
		ticket, _, err := findTicketAndDraft(data, ticketID)
		if err != nil {
			return err
		}
		snapshot := findSnapshot(data.Snapshots[ticketID], snapshotID)
		if snapshot == nil {
			return newAppError(404, "snapshot_not_found", "待发送快照不存在")
		}
		result.Snapshot = snapshot
		result.TicketReplyID = snapshot.TicketReplyID
		if snapshot.Status == "sent" {
			result.AlreadySent = true
			return nil
		}

		now := nowUTC()
		snapshot.Attempts++
		replyID := fmt.Sprintf("reply-%s", snapshot.ID)
		if existing := findTicketReply(ticket, snapshot.ID); existing != nil {
			replyID = existing.ID
		} else {
			reply := TicketReply{
				ID: replyID, SnapshotID: snapshot.ID,
				Summary:    snapshot.Fields[fieldSummary].Value,
				Suggestion: snapshot.Fields[fieldSuggestion].Value,
				Reply:      snapshot.Fields[fieldReply].Value,
				Agent:      snapshot.CreatedBy, CreatedAt: now,
			}
			ticket.Replies = append(ticket.Replies, reply)
			ticket.Status = "pending"
			ticket.UpdatedAt = now
		}

		snapshot.Status = "sent"
		snapshot.SentAt = &now
		snapshot.LastError = ""
		snapshot.TicketReplyID = replyID
		result.TicketReplyID = replyID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func findTicketReply(ticket *Ticket, snapshotID string) *TicketReply {
	for i := range ticket.Replies {
		if ticket.Replies[i].SnapshotID == snapshotID {
			return &ticket.Replies[i]
		}
	}
	return nil
}
