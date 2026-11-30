package service

import (
	"encoding/json"
	"fmt"

	"leadscore/internal/domain"
	"leadscore/internal/store"
)

// MergeInput 合并入参；SurvivorID 为空时自动选分数最高、历史最长者。
type MergeInput struct {
	SurvivorID string   `json:"survivorId"`
	LeadIDs    []string `json:"leadIds"`
	Operator   string   `json:"operator"`
	Reason     string   `json:"reason"`
}

func cloneLead(l *domain.Lead) *domain.Lead {
	data, _ := json.Marshal(l)
	var cp domain.Lead
	_ = json.Unmarshal(data, &cp)
	return &cp
}

// Merge 合并重复线索：保留来源并集，被并线索以完整快照形式留存以便撤销。
func (s *Service) Merge(in MergeInput) (*domain.MergeRecord, error) {
	var rec *domain.MergeRecord
	err := s.store.Write(func(db *domain.DB) error {
		ids := dedup(in.LeadIDs)
		if len(ids) < 2 {
			return fmt.Errorf("至少需要两条线索才能合并")
		}
		leads := make(map[string]*domain.Lead, len(ids))
		for _, id := range ids {
			l, err := findLead(db, id)
			if err != nil {
				return err
			}
			if l.Status != domain.StatusActive {
				return fmt.Errorf("%w: %s 已被合并", ErrMerged, id)
			}
			leads[id] = l
		}
		survivorID := in.SurvivorID
		if survivorID == "" {
			survivorID = pickSurvivor(leads, ids)
		}
		survivor, ok := leads[survivorID]
		if !ok {
			return fmt.Errorf("%w: 保留线索 %s", store.ErrNotFound, survivorID)
		}

		record := &domain.MergeRecord{
			SurvivorID:       survivor.ID,
			MergedIDs:        []string{},
			Operator:         in.Operator,
			Reason:           in.Reason,
			CreatedAt:        s.now(),
			SurvivorSnapshot: cloneLead(survivor),
			MergedSnapshots:  []*domain.Lead{},
		}

		for _, id := range ids {
			if id == survivor.ID {
				continue
			}
			other := leads[id]
			record.MergedSnapshots = append(record.MergedSnapshots, cloneLead(other))
			record.MergedIDs = append(record.MergedIDs, id)

			mergeSources(survivor, other)
			mergeTextFields(survivor, other)
			survivor.Attributes = mergeAttributes(survivor.Attributes, other.Attributes)
			survivor.MergedFrom = append(survivor.MergedFrom, id)

			other.Status = domain.StatusMerged
			other.MergedInto = survivor.ID
			other.UpdatedAt = s.now()
		}
		survivor.UpdatedAt = s.now()
		appendEvent(db, survivor, domain.ScoreEvent{
			Score:    survivor.Score,
			Delta:    0,
			Trigger:  domain.TriggerMerge,
			Note:     fmt.Sprintf("合并线索 %v；保留全部来源，评分沿用保留记录", record.MergedIDs),
			Operator: in.Operator,
		})

		db.SeqMerge++
		record.ID = fmt.Sprintf("M-%04d", db.SeqMerge)
		db.Merges = append(db.Merges, record)
		rec = record
		return nil
	})
	return rec, err
}

// UndoMerge 按快照还原合并；操作人单独记录。
func (s *Service) UndoMerge(mergeID, operator string) (*domain.MergeRecord, error) {
	var rec *domain.MergeRecord
	err := s.store.Write(func(db *domain.DB) error {
		var record *domain.MergeRecord
		for _, m := range db.Merges {
			if m.ID == mergeID {
				record = m
				break
			}
		}
		if record == nil {
			return fmt.Errorf("%w: 合并记录 %s", store.ErrNotFound, mergeID)
		}
		if record.Undone {
			return ErrAlreadyUndone
		}
		survivor, err := findLead(db, record.SurvivorID)
		if err != nil {
			return err
		}
		restoreLead(survivor, record.SurvivorSnapshot)
		for _, snap := range record.MergedSnapshots {
			merged, err := findLead(db, snap.ID)
			if err != nil {
				return err
			}
			restoreLead(merged, snap)
		}
		now := s.now()
		record.Undone = true
		record.UndoneAt = &now
		record.UndoneBy = operator
		appendEvent(db, survivor, domain.ScoreEvent{
			Score:    survivor.Score,
			Delta:    0,
			Trigger:  domain.TriggerUndo,
			Note:     fmt.Sprintf("撤销合并 %s，按快照还原", record.ID),
			Operator: operator,
		})
		rec = record
		return nil
	})
	return rec, err
}

func restoreLead(target, snap *domain.Lead) {
	cp := cloneLead(snap)
	*target = *cp
	target.UpdatedAt = timeNow()
}

func pickSurvivor(leads map[string]*domain.Lead, ids []string) string {
	best := ids[0]
	for _, id := range ids[1:] {
		b, l := leads[best], leads[id]
		if l.Score > b.Score || (l.Score == b.Score && len(l.History) > len(b.History)) {
			best = id
		}
	}
	return best
}

func dedup(ids []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
