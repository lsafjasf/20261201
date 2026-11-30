package service

import (
	"fmt"

	"leadscore/internal/domain"
	"leadscore/internal/store"
)

// ListLeads 返回全部线索（含已合并），按创建顺序。
func (s *Service) ListLeads() []*domain.Lead {
	var out []*domain.Lead
	s.store.Read(func(db *domain.DB) {
		out = make([]*domain.Lead, len(db.Leads))
		copy(out, db.Leads)
	})
	return out
}

// GetLead 返回单条线索。
func (s *Service) GetLead(id string) (*domain.Lead, error) {
	var out *domain.Lead
	var err error
	s.store.Read(func(db *domain.DB) {
		out, err = findLead(db, id)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ListMerges 返回合并审计记录，新记录在前。
func (s *Service) ListMerges() []*domain.MergeRecord {
	var out []*domain.MergeRecord
	s.store.Read(func(db *domain.DB) {
		out = make([]*domain.MergeRecord, len(db.Merges))
		copy(out, db.Merges)
	})
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// GetConfig 返回当前配置。
func (s *Service) GetConfig() domain.Config {
	var cfg domain.Config
	s.store.Read(func(db *domain.DB) { cfg = db.Config })
	return cfg
}

// SetConfig 更新漂移阈值（1-100）。
func (s *Service) SetConfig(cfg domain.Config) (domain.Config, error) {
	if cfg.DriftThreshold < 1 || cfg.DriftThreshold > 100 {
		return cfg, fmt.Errorf("漂移阈值必须在 1-100 之间")
	}
	err := s.store.Write(func(db *domain.DB) error {
		db.Config = cfg
		return nil
	})
	if err != nil {
		return cfg, err
	}
	return cfg, nil
}

// ErrNotFound 透出存储层未找到错误，便于 HTTP 层判断。
func IsNotFound(err error) bool { return err == store.ErrNotFound }
