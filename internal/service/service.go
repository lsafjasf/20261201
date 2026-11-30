// Package service 承载业务逻辑：评分、人工冻结、重复检测、合并与撤销。
package service

import (
	"errors"
	"fmt"
	"time"

	"leadscore/internal/domain"
	"leadscore/internal/model"
	"leadscore/internal/store"
)

var (
	ErrFrozen        = errors.New("线索已冻结，需先解冻或明确重算")
	ErrScoreRange    = errors.New("人工分数必须在 0-100 之间")
	ErrMerged        = errors.New("该线索已被合并，不能操作")
	ErrAlreadyUndone = errors.New("该合并记录已撤销")
)

type Service struct {
	store *store.Store
}

func New(st *store.Store) *Service {
	return &Service{store: st}
}

// CreateInput 是创建线索的入参。
type CreateInput struct {
	Company     string            `json:"company"`
	ContactName string            `json:"contactName"`
	Email       string            `json:"email"`
	Phone       string            `json:"phone"`
	Attributes  domain.Attributes `json:"attributes"`
	Sources     []domain.Source   `json:"sources"`
	Operator    string            `json:"operator"`
}

func (s *Service) now() time.Time { return time.Now().UTC() }

// findActive 在 db 中查找未合并的线索。
func findLead(db *domain.DB, id string) (*domain.Lead, error) {
	for _, l := range db.Leads {
		if l.ID == id {
			return l, nil
		}
	}
	return nil, fmt.Errorf("%w: %s", store.ErrNotFound, id)
}

// appendEvent 追加一条评分事件。
func appendEvent(db *domain.DB, lead *domain.Lead, ev domain.ScoreEvent) {
	db.SeqEvent++
	ev.ID = fmt.Sprintf("EV-%04d", db.SeqEvent)
	ev.Time = time.Now().UTC()
	lead.History = append(lead.History, ev)
}

// Create 创建线索并用 mock 模型给出初始分数。
func (s *Service) Create(in CreateInput) (*domain.Lead, error) {
	var out *domain.Lead
	err := s.store.Write(func(db *domain.DB) error {
		db.SeqLead++
		now := s.now()
		lead := &domain.Lead{
			ID:          fmt.Sprintf("L-%04d", db.SeqLead),
			Company:     in.Company,
			ContactName: in.ContactName,
			Email:       in.Email,
			Phone:       in.Phone,
			Attributes:  in.Attributes,
			Sources:     normalizeSources(in.Sources, now),
			Status:      domain.StatusActive,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		score, factors := model.Score(lead.Attributes)
		lead.Score = score
		lead.LastFactors = factors
		appendEvent(db, lead, domain.ScoreEvent{
			Score:    score,
			Delta:    score,
			Trigger:  domain.TriggerInit,
			Reasons:  factors,
			Note:     "线索创建，模型初始评分",
			Operator: in.Operator,
		})
		db.Leads = append(db.Leads, lead)
		out = lead
		return nil
	})
	return out, err
}

// UpdateInput 更新线索属性；冻结线索默认拒绝，explicitRescore 可绕过并解冻。
type UpdateInput struct {
	Company         *string            `json:"company"`
	ContactName     *string            `json:"contactName"`
	Email           *string            `json:"email"`
	Phone           *string            `json:"phone"`
	Attributes      *domain.Attributes `json:"attributes"`
	ExplicitRescore bool               `json:"explicitRescore"`
	Operator        string             `json:"operator"`
}

// Update 更新资料；未冻结线索自动重算，冻结线索需要明确重算。
func (s *Service) Update(id string, in UpdateInput) (*domain.Lead, error) {
	var out *domain.Lead
	err := s.store.Write(func(db *domain.DB) error {
		lead, err := findLead(db, id)
		if err != nil {
			return err
		}
		if lead.Status == domain.StatusMerged {
			return ErrMerged
		}
		if lead.Frozen && !in.ExplicitRescore {
			return ErrFrozen
		}
		changed := applyUpdates(lead, in)
		lead.UpdatedAt = s.now()
		if lead.Frozen && in.ExplicitRescore {
			lead.Frozen = false
		}
		if changed && !lead.Frozen {
			s.rescoreLocked(db, lead, domain.TriggerAuto, in.Operator, "属性更新触发自动重算")
		}
		out = lead
		return nil
	})
	return out, err
}

func applyUpdates(lead *domain.Lead, in UpdateInput) bool {
	changed := false
	if in.Company != nil && *in.Company != lead.Company {
		lead.Company = *in.Company
		changed = true
	}
	if in.ContactName != nil {
		lead.ContactName = *in.ContactName
	}
	if in.Email != nil {
		lead.Email = *in.Email
	}
	if in.Phone != nil {
		lead.Phone = *in.Phone
	}
	if in.Attributes != nil && *in.Attributes != lead.Attributes {
		lead.Attributes = *in.Attributes
		changed = true
	}
	return changed
}

// Rescore 明确要求模型重算，会解除冻结。
func (s *Service) Rescore(id, operator string) (*domain.Lead, error) {
	var out *domain.Lead
	err := s.store.Write(func(db *domain.DB) error {
		lead, err := findLead(db, id)
		if err != nil {
			return err
		}
		if lead.Status == domain.StatusMerged {
			return ErrMerged
		}
		lead.Frozen = false
		lead.UpdatedAt = s.now()
		s.rescoreLocked(db, lead, domain.TriggerAuto, operator, "人工触发模型重算")
		out = lead
		return nil
	})
	return out, err
}

// ManualInput 人工改分，改后冻结直到下次明确更新。
type ManualInput struct {
	Score    int    `json:"score"`
	Reason   string `json:"reason"`
	Operator string `json:"operator"`
}

func (s *Service) ManualScore(id string, in ManualInput) (*domain.Lead, error) {
	if in.Score < 0 || in.Score > 100 {
		return nil, ErrScoreRange
	}
	var out *domain.Lead
	err := s.store.Write(func(db *domain.DB) error {
		lead, err := findLead(db, id)
		if err != nil {
			return err
		}
		if lead.Status == domain.StatusMerged {
			return ErrMerged
		}
		old := lead.Score
		lead.Score = in.Score
		lead.Frozen = true
		lead.UpdatedAt = s.now()
		note := in.Reason
		if note == "" {
			note = "人工调整评分"
		}
		appendEvent(db, lead, domain.ScoreEvent{
			Score:    in.Score,
			Delta:    in.Score - old,
			Trigger:  domain.TriggerManual,
			Note:     note,
			Operator: in.Operator,
		})
		out = lead
		return nil
	})
	return out, err
}

// Unfreeze 解除人工冻结。
func (s *Service) Unfreeze(id, operator string) (*domain.Lead, error) {
	var out *domain.Lead
	err := s.store.Write(func(db *domain.DB) error {
		lead, err := findLead(db, id)
		if err != nil {
			return err
		}
		lead.Frozen = false
		lead.UpdatedAt = s.now()
		out = lead
		return nil
	})
	return out, err
}
