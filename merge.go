package main

import "strings"

func (s *Service) SaveFields(ticketID string, req SaveFieldsRequest) error {
	if len(req.Values) == 0 {
		return newAppError(400, "empty_change", "没有需要保存的字段")
	}
	for field, value := range req.Values {
		if err := validateField(field); err != nil {
			return err
		}
		if strings.TrimSpace(value) == "" {
			return newAppError(400, "empty_value", "字段内容不能为空")
		}
		if strings.TrimSpace(req.Base[field]) == "" {
			return newAppError(400, "missing_base", "缺少字段编辑基线，请刷新后重试")
		}
	}

	mutationID := cleanMutationID(req.MutationID)
	return s.store.Update(func(data *Data) error {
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
				if existing.Kind != "save_fields" {
					return newAppError(409, "mutation_reused", "该操作标识已被其他操作使用")
				}
				return nil
			}
		}

		now := nowUTC()
		changed := false
		for _, field := range fieldOrder {
			value, requested := req.Values[field]
			if !requested {
				continue
			}
			state := draft.Fields[field]
			if state == nil {
				return newAppError(400, "invalid_field", "字段状态不存在")
			}
			current := activeVersion(state)
			if current == nil {
				return newAppError(500, "broken_draft", "字段版本状态异常")
			}
			if value == current.Value {
				continue
			}
			if existing := hasOpenConflict(draft, field); existing != nil {
				return newAppError(409, "field_conflicted", "该字段有未处理的冲突，请先选择版本后再编辑")
			}

			baseID := req.Base[field]
			base := findVersion(state, baseID)
			if base == nil {
				return newAppError(409, "stale_base", "编辑基线已失效，请刷新后重试")
			}
			number := len(state.Versions) + 1
			version := &FieldVersion{
				ID: newVersionID(field, number), Field: field, Number: number,
				Value: value, Source: agentSource(), Author: actor, CreatedAt: now,
				ChangeKind: "edit", BasedOn: baseID,
			}

			if baseID == current.ID {
				appendVersion(state, version)
				state.ActiveVersionID = version.ID
			} else {
				conflict := &Conflict{
					ID: newResourceID("cf"), Field: field,
					BaseVersionID: baseID, ActiveVersionID: current.ID,
					IncomingVersionID: version.ID, Status: "open",
					CreatedBy: actor, CreatedAt: now,
				}
				version.ChangeKind = "conflict"
				version.ConflictID = conflict.ID
				appendVersion(state, version)
				draft.Conflicts = append(draft.Conflicts, conflict)
			}
			changed = true
		}

		if mutationID != "" {
			data.Mutations[mutationID] = MutationRecord{
				ID: mutationID, TicketID: ticketID, Kind: "save_fields", CreatedAt: now,
			}
		}
		if changed {
			draft.Revision++
			draft.UpdatedAt = now
		}
		return nil
	})
}

func agentSource() Source {
	return Source{Type: "agent", Label: "客服编辑"}
}

func (s *Service) ResolveConflict(ticketID, conflictID string, req ResolveConflictRequest) error {
	mutationID := cleanMutationID(req.MutationID)
	return s.store.Update(func(data *Data) error {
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
				if existing.Kind != "resolve_conflict" {
					return newAppError(409, "mutation_reused", "该操作标识已被其他操作使用")
				}
				return nil
			}
		}

		var conflict *Conflict
		for _, candidate := range draft.Conflicts {
			if candidate.ID == conflictID {
				conflict = candidate
				break
			}
		}
		if conflict == nil {
			return newAppError(404, "conflict_not_found", "冲突不存在")
		}
		if conflict.Status != "open" {
			return newAppError(409, "conflict_resolved", "该冲突已经处理")
		}
		state := draft.Fields[conflict.Field]
		chosen := findVersion(state, req.VersionID)
		if chosen == nil {
			return newAppError(400, "version_not_found", "所选版本不存在")
		}
		if chosen.Field != conflict.Field {
			return newAppError(400, "version_field_mismatch", "所选版本不属于该字段")
		}
		allowed := req.VersionID == conflict.BaseVersionID ||
			req.VersionID == conflict.ActiveVersionID ||
			req.VersionID == conflict.IncomingVersionID
		if !allowed {
			return newAppError(400, "invalid_conflict_choice", "请选择冲突中的版本")
		}

		now := nowUTC()
		state.ActiveVersionID = chosen.ID
		conflict.Status = "resolved"
		conflict.ResolvedVersionID = chosen.ID
		conflict.ResolvedBy = &actor
		conflict.ResolvedAt = &now
		draft.Revision++
		draft.UpdatedAt = now
		if mutationID != "" {
			data.Mutations[mutationID] = MutationRecord{
				ID: mutationID, TicketID: ticketID, Kind: "resolve_conflict", CreatedAt: now,
			}
		}
		return nil
	})
}

func (s *Service) ActivateVersion(ticketID, versionID string, req ActivateVersionRequest) error {
	mutationID := cleanMutationID(req.MutationID)
	return s.store.Update(func(data *Data) error {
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
				if existing.Kind != "activate_version" {
					return newAppError(409, "mutation_reused", "该操作标识已被其他操作使用")
				}
				return nil
			}
		}

		var state *FieldState
		var target *FieldVersion
		for _, field := range fieldOrder {
			candidateState := draft.Fields[field]
			if candidateState == nil {
				continue
			}
			if candidate := findVersion(candidateState, versionID); candidate != nil {
				state = candidateState
				target = candidate
				break
			}
		}
		if target == nil {
			return newAppError(404, "version_not_found", "版本不存在")
		}
		if state.ActiveVersionID == target.ID {
			return nil
		}
		if open := hasOpenConflict(draft, target.Field); open != nil {
			return newAppError(409, "field_conflicted", "请先处理该字段的冲突")
		}

		now := nowUTC()
		number := len(state.Versions) + 1
		restored := &FieldVersion{
			ID: newVersionID(target.Field, number), Field: target.Field, Number: number,
			Value: target.Value, Source: target.Source, Author: actor,
			CreatedAt: now, ChangeKind: "restored", BasedOn: state.ActiveVersionID,
			RestoredFrom: target.ID,
		}
		appendVersion(state, restored)
		state.ActiveVersionID = restored.ID
		draft.Revision++
		draft.UpdatedAt = now
		if mutationID != "" {
			data.Mutations[mutationID] = MutationRecord{
				ID: mutationID, TicketID: ticketID, Kind: "activate_version", CreatedAt: now,
			}
		}
		return nil
	})
}

func (s *Service) Generate(ticketID string, req GenerateRequest) error {
	fields := req.Fields
	if len(fields) == 0 {
		fields = fieldOrder
	}
	seen := map[string]bool{}
	for _, field := range fields {
		if err := validateField(field); err != nil {
			return err
		}
		if seen[field] {
			return newAppError(400, "duplicate_field", "字段列表包含重复项")
		}
		seen[field] = true
	}

	return s.store.Update(func(data *Data) error {
		ticket, draft, err := findTicketAndDraft(data, ticketID)
		if err != nil {
			return err
		}
		_, err = findAgent(data, req.Actor)
		if err != nil {
			return err
		}
		for _, field := range fields {
			if open := hasOpenConflict(draft, field); open != nil {
				return newAppError(409, "field_conflicted", "请先处理字段冲突，再重新生成 AI 建议")
			}
		}

		now := nowUTC()
		for _, field := range fields {
			state := draft.Fields[field]
			number := len(state.Versions) + 1
			version := &FieldVersion{
				ID: newVersionID(field, number), Field: field, Number: number,
				Value:  s.model.Generate(ticket, field, number),
				Source: Source{Type: "ai", Label: "本地 Mock 模型", Model: "relay-mock-copilot-v1"},
				Author: seedCopilot(), CreatedAt: now, ChangeKind: "generated",
				BasedOn: state.ActiveVersionID,
			}
			appendVersion(state, version)
			state.ActiveVersionID = version.ID
		}
		draft.Revision++
		draft.UpdatedAt = now
		return nil
	})
}
