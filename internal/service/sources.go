package service

import (
	"errors"
	"fmt"
	"time"

	"freshness/internal/domain"
	"freshness/internal/store"
)

// UpdateSourceRequest 来源文件更新入参；版本号留空则自动递增。
type UpdateSourceRequest struct {
	Version string `json:"version"`
	Note    string `json:"note"`
	By      string `json:"by"`
}

// UpdateSource 登记来源文件的新版本，并重新打开所有引用该来源的条目结论。
func (s *Service) UpdateSource(sourceID string, req UpdateSourceRequest) (View, error) {
	if req.By == "" {
		req.By = "system"
	}
	err := s.store.Mutate(func(data *domain.StoreFile) error {
		si, src := store.FindSource(data, sourceID)
		if si < 0 {
			return errors.New("来源不存在: " + sourceID)
		}
		now := s.now()
		oldVersion := src.Version
		if req.Version == "" {
			req.Version = bumpVersion(oldVersion)
		}
		if req.Version == oldVersion {
			return errors.New("新版本号必须与当前版本不同")
		}
		src.Version = req.Version
		src.VersionTime = now.Format(time.RFC3339)
		data.Sources[si] = *src

		// 引用该来源的条目：作废旧人工确认、标记重开，再统一重算。
		for i := range data.Entries {
			entry := &data.Entries[i]
			references := false
			for _, ref := range entry.Sources {
				if ref.SourceID == sourceID {
					references = true
				}
			}
			if !references {
				continue
			}
			if entry.Manual != nil {
				entry.Manual.Superseded = true
				entry.Manual.Active = false
				entry.Manual.ResolvedDrift = false
			}
			entry.Reopened = true
			data.Entries[i] = *entry

			from := entry.Status
			s.engine.SetSources(data.Sources)
			ev := s.engine.Evaluate(*entry, now)
			entry.Score = ev.Score
			entry.StatusReason = ev.Reason
			entry.EvaluatedAt = now.Format(time.RFC3339)
			data.Entries[i] = *entry

			detail := fmt.Sprintf("来源《%s》从 %s 更新至 %s，结论重新打开", src.Title, oldVersion, req.Version)
			if req.Note != "" {
				detail += "。" + req.Note
			}
			if from != ev.Status {
				s.store.AppendAuditLocked(domain.AuditEvent{
					At: now, EntryID: entry.ID, Action: "source_update",
					FromStatus: from, ToStatus: ev.Status,
					Trigger: domain.TriggerSourceDrift, Detail: detail, By: req.By,
				})
			} else {
				// 即使状态未变，重开本身也要留痕。
				s.store.AppendAuditLocked(domain.AuditEvent{
					At: now, EntryID: entry.ID, Action: "source_reopen",
					FromStatus: from, ToStatus: ev.Status,
					Trigger: domain.TriggerSourceDrift, Detail: detail, By: req.By,
				})
			}
		}
		return nil
	})
	if err != nil {
		return View{}, err
	}
	return s.Snapshot(), nil
}

// bumpVersion 模拟版本号递增：v3.2 -> v3.3；无法解析则追加 -rev。
func bumpVersion(v string) string {
	for i := len(v) - 1; i >= 0; i-- {
		if v[i] == '.' {
			prefix := v[:i+1]
			var num int
			if _, err := fmt.Sscanf(v[i+1:], "%d", &num); err == nil {
				return fmt.Sprintf("%s%d", prefix, num+1)
			}
		}
	}
	return v + "-rev1"
}

// Audit 按条目或触发类型过滤审计日志；空参数返回全部。
func (s *Service) Audit(entryID, trigger string) []domain.AuditEvent {
	snap := s.store.Snapshot()
	out := []domain.AuditEvent{}
	for _, ev := range snap.Audit {
		if entryID != "" && ev.EntryID != entryID {
			continue
		}
		if trigger != "" && ev.Trigger != trigger {
			continue
		}
		out = append(out, ev)
	}
	return out
}
