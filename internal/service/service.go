// Package service 承载简历版本化与并发确认的业务规则。
package service

import (
	"fmt"
	"time"

	"resumereview/internal/model"
	"resumereview/internal/parser"
	"resumereview/internal/store"
)

// DecisionError 承载乐观锁冲突，HTTP 层据此返回 409。
type DecisionError struct {
	Conflict *model.ConflictRecord
}

func (e *DecisionError) Error() string {
	return fmt.Sprintf("字段 %s 已被其他审核人更新（rev %d -> %d）",
		e.Conflict.Field, e.Conflict.ExpectedRev, e.Conflict.CurrentRev)
}

type Service struct {
	store *store.Store
}

func New(st *store.Store) *Service {
	return &Service{store: st}
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

func (s *Service) nextID(c *model.Candidate) string {
	c.Seq++
	return fmt.Sprintf("%s-%03d", c.ID, c.Seq)
}

func (s *Service) appendAudit(c *model.Candidate, ev model.AuditEvent) {
	ev.ID = s.nextID(c)
	ev.At = now()
	ev.CandidateID = c.ID
	c.Audit = append(c.Audit, ev)
}

// Create 由首版简历创建候选人聚合。
func (s *Service) Create(raw, source string) (*model.Candidate, error) {
	res, err := parser.Parse(raw)
	if err != nil {
		return nil, err
	}
	cid := store.NewID()
	nowStr := now()
	c := &model.Candidate{
		ID:        cid,
		Name:      res.Values["name"],
		CreatedAt: nowStr,
		Versions:  []model.ResumeVersion{},
		Fields:    map[string]*model.FieldState{},
	}
	vid := s.nextID(c)
	c.Versions = append(c.Versions, model.ResumeVersion{
		ID:         vid,
		Source:     source,
		Parser:     res.Parser,
		UploadedAt: nowStr,
		RawContent: raw,
		Values:     res.Values,
	})
	for _, key := range model.FieldKeys {
		c.Fields[key] = &model.FieldState{
			Key: key, Current: res.Values[key], SourceVersion: vid,
			Rev: 1, Status: model.StatusPending, UpdatedAt: nowStr,
		}
		s.appendAudit(c, model.AuditEvent{
			Action: model.ActionInit, Field: key, Version: vid,
			ToValue: res.Values[key], ToSource: source,
			RevBefore: 0, RevAfter: 1, Note: "首版简历导入",
		})
	}
	if err := s.store.Create(c); err != nil {
		return nil, err
	}
	return c, nil
}

// UploadVersion 解析新版简历并与当前字段对齐：变化字段进入待确认并保留来源。
func (s *Service) UploadVersion(id, raw, source string) (*model.Candidate, error) {
	res, err := parser.Parse(raw)
	if err != nil {
		return nil, err
	}
	return s.store.Update(id, func(c *model.Candidate) error {
		if res.Values["name"] != c.Name {
			return fmt.Errorf("姓名不一致：该候选人是 %q，上传内容为 %q", c.Name, res.Values["name"])
		}
		vid := s.nextID(c)
		ver := model.ResumeVersion{
			ID:         vid,
			Source:     source,
			Parser:     res.Parser,
			UploadedAt: now(),
			RawContent: raw,
			Values:     res.Values,
		}
		c.Versions = append(c.Versions, ver)

		for _, key := range model.FieldKeys {
			newValue := res.Values[key]
			fs := c.Fields[key]
			if newValue == fs.Current {
				continue
			}
			oldValue, oldSource := fs.Current, fs.SourceVersion
			fs.Current = newValue
			fs.SourceVersion = vid
			fs.Status = model.StatusPending
			fs.UpdatedBy = ""
			fs.UpdatedAt = ver.UploadedAt
			fs.Rev++
			s.appendAudit(c, model.AuditEvent{
				Action: model.ActionUpload, Field: key, Version: vid,
				FromValue: oldValue, ToValue: newValue,
				FromSource: oldSource, ToSource: vid,
				RevBefore: fs.Rev - 1, RevAfter: fs.Rev,
				Note: "新版简历对齐字段变化，来源: " + source,
			})
		}
		return nil
	})
}
