package service

import (
	"errors"
	"time"

	"freshness/internal/domain"
	"freshness/internal/engine"
	"freshness/internal/model"
	"freshness/internal/store"
)

// Service 编排规则引擎、本地 mock 模型、JSON 存储与审计日志。
type Service struct {
	store   *store.Store
	engine  *engine.Engine
	model   *model.MockModel
	nowFunc func() time.Time
}

func New(st *store.Store) *Service {
	snap := st.Snapshot()
	return &Service{
		store:   st,
		engine:  engine.New(snap.Rules, snap.Sources),
		model:   model.New(),
		nowFunc: time.Now,
	}
}

// SetClock 注入固定时钟，便于确定性测试与前端「时间旅行」演示。
func (s *Service) SetClock(now time.Time) {
	if now.IsZero() {
		s.nowFunc = time.Now
		return
	}
	s.nowFunc = func() time.Time { return now }
}

func (s *Service) now() time.Time { return s.nowFunc().UTC() }

// View 是返回给前端的聚合视图。
type View struct {
	Now     time.Time           `json:"now"`
	Rules   domain.Rules        `json:"rules"`
	Sources []domain.Source     `json:"sources"`
	Entries []EntryView         `json:"entries"`
	Audit   []domain.AuditEvent `json:"audit"`
}

// EntryView 在条目之上附带完整判定解释与 mock 模型摘要。
type EntryView struct {
	domain.Entry
	Evaluation   domain.Evaluation `json:"evaluation"`
	ModelSummary string            `json:"modelSummary"`
}

// Snapshot 重新计算所有条目状态（只读，不落库），组装聚合视图。
func (s *Service) Snapshot() View {
	snap := s.store.Snapshot()
	now := s.now()
	s.engine.SetSources(snap.Sources)

	views := make([]EntryView, 0, len(snap.Entries))
	for _, entry := range snap.Entries {
		ev := s.engine.Evaluate(entry, now)
		views = append(views, EntryView{
			Entry:        entry,
			Evaluation:   ev,
			ModelSummary: s.model.Explain(entry, ev),
		})
	}
	audit := snap.Audit
	if audit == nil {
		audit = []domain.AuditEvent{}
	}
	return View{Now: now, Rules: snap.Rules, Sources: snap.Sources, Entries: views, Audit: audit}
}

// evaluateAndPersist 在写事务内重算单个条目；状态变化时追加审计日志。
func (s *Service) evaluateAndPersist(data *domain.StoreFile, idx int, action, triggerOverride, detail, by string) error {
	s.engine.SetSources(data.Sources)
	now := s.now()
	entry := &data.Entries[idx]
	from := entry.Status
	ev := s.engine.Evaluate(*entry, now)

	entry.Score = ev.Score
	entry.StatusReason = ev.Reason
	entry.EvaluatedAt = now.Format(time.RFC3339)
	entry.Reopened = ev.Reopened

	if triggerOverride != "" {
		ev.Trigger = triggerOverride
	}

	if from != ev.Status {
		data.Entries[idx] = *entry
		s.store.AppendAuditLocked(domain.AuditEvent{
			At:         now,
			EntryID:    entry.ID,
			Action:     action,
			FromStatus: from,
			ToStatus:   ev.Status,
			Trigger:    ev.Trigger,
			Detail:     detail,
			By:         by,
		})
	}
	data.Entries[idx] = *entry
	return nil
}

// RecomputeAll 重算全部条目，用于启动时或规则变更后刷新状态。
func (s *Service) RecomputeAll() error {
	return s.store.Mutate(func(data *domain.StoreFile) error {
		for i := range data.Entries {
			if err := s.evaluateAndPersist(data, i, "recompute", "", "系统重新计算新鲜度", "system"); err != nil {
				return err
			}
		}
		return nil
	})
}

// EvaluateOne 返回单条目的判定解释，不修改数据。
func (s *Service) EvaluateOne(id string) (EntryView, error) {
	snap := s.store.Snapshot()
	idx, entry := store.FindEntry(&snap, id)
	if idx < 0 {
		return EntryView{}, errors.New("条目不存在: " + id)
	}
	s.engine.SetSources(snap.Sources)
	ev := s.engine.Evaluate(*entry, s.now())
	return EntryView{Entry: *entry, Evaluation: ev, ModelSummary: s.model.Explain(*entry, ev)}, nil
}
