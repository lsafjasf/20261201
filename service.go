package main

import (
	"errors"
	"fmt"
	"time"
)

const (
	remindWindow   = 72 * time.Hour // 到期前 72h 内生成提醒
	roundInterval  = 24 * time.Hour // 相邻两轮跟进的最小间隔
	bizStartHour   = 8              // 客户当地工作时间
	bizEndHour     = 20
	maxFollowRound = 3
)

var (
	ErrAlreadySent  = errors.New("该邮件已发送，重复点击不会创建新邮件")
	ErrSendInFlight = errors.New("该邮件正在发送中，请勿重复操作")
	ErrNotFound     = errors.New("记录不存在")
	ErrNotSendable  = errors.New("当前状态不可发送")
)

type Service struct {
	store  *Store
	model  ModelClient
	mailer *MockMailer
	now    func() time.Time // 可注入时钟，便于测试
	seq    int
}

func NewService(s *Store, m ModelClient, ml *MockMailer) *Service {
	return &Service{store: s, model: m, mailer: ml, now: time.Now}
}

func (s *Service) nextID(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixNano(), s.seq)
}

// GenerateReminders 扫描报价有效期，生成联系提醒与草稿。
// 幂等：同一报价同一轮次只生成一条跟进记录。
func (s *Service) GenerateReminders(now time.Time) (int, error) {
	created := 0
	err := s.store.Update(func(d *Data) error {
		for i := range d.Quotes {
			q := &d.Quotes[i]
			if now.After(q.ValidUntil) || q.ValidUntil.Sub(now) > remindWindow {
				continue // 未进入提醒窗口或已过期
			}
			rounds := 0
			hasOpen := false // 是否存在未发送的跟进
			var lastSentAt *time.Time
			for _, f := range d.FollowUps {
				if f.QuoteID != q.ID {
					continue
				}
				rounds++
				if f.Status != StatusSent {
					hasOpen = true
				}
				if f.SentAt != nil && (lastSentAt == nil || f.SentAt.After(*lastSentAt)) {
					t := *f.SentAt
					lastSentAt = &t
				}
			}
			if hasOpen || rounds >= maxFollowRound {
				continue
			}
			if lastSentAt != nil && now.Sub(*lastSentAt) < roundInterval {
				continue // 距上轮发送不足 24h
			}
			c := findCustomer(d, q.CustomerID)
			if c == nil {
				continue
			}
			subject, body, err := s.model.DraftFollowUp(q, c, rounds+1)
			if err != nil {
				return err
			}
			to := ""
			if len(c.Contacts) > 0 {
				to = c.Contacts[0].Email
			}
			d.FollowUps = append(d.FollowUps, FollowUp{
				ID: s.nextID("fu"), QuoteID: q.ID, CustomerID: c.ID,
				Round: rounds + 1, Status: StatusDraft, Source: SourceAuto,
				Subject: subject, Body: body, ToEmail: to,
				RemindAt: now, CreatedAt: now,
			})
			created++
		}
		return nil
	})
	return created, err
}

// preSendCheck 发送前检查：客户存在、有时区、有联系人、
// 且客户当地时间处于工作时段。
func preSendCheck(d *Data, f *FollowUp, now time.Time) error {
	c := findCustomer(d, f.CustomerID)
	if c == nil {
		return errors.New("客户不存在")
	}
	if len(c.Contacts) == 0 {
		return errors.New("客户缺少联系人，无法发送")
	}
	loc, err := time.LoadLocation(c.Timezone)
	if err != nil {
		return fmt.Errorf("客户时区无效: %s", c.Timezone)
	}
	hour := now.In(loc).Hour()
	if hour < bizStartHour || hour >= bizEndHour {
		return fmt.Errorf("客户当地时间 %02d 点不在工作时段(%d-%d点)，已拦截",
			hour, bizStartHour, bizEndHour)
	}
	return nil
}

// Send 发送跟进邮件。source 记录最终来源（auto/manual）。
// 幂等：已发送或发送中的记录直接返回，不会创建重复邮件。
func (s *Service) Send(id, source string) (*FollowUp, error) {
	now := s.now()
	var checkErr error
	// 第一阶段：状态校验 + 前置检查 + 置为 sending（持锁，防重复点击）
	err := s.store.Update(func(d *Data) error {
		f := findFollowUp(d, id)
		if f == nil {
			return ErrNotFound
		}
		switch f.Status {
		case StatusSent:
			return ErrAlreadySent
		case StatusSending:
			return ErrSendInFlight
		}
		if err := preSendCheck(d, f, now); err != nil {
			// 前置检查失败：标记失败并保留原文，等待人工处理
			f.Status = StatusFailed
			f.LastError = err.Error()
			f.Attempts++
			checkErr = err
			return nil
		}
		f.Status = StatusSending
		f.Attempts++
		return nil
	})
	if err != nil {
		return nil, err
	}
	if checkErr != nil {
		return s.getFollowUp(id), checkErr
	}

	// 第二阶段：调用邮件接口（mock），根据结果落定最终状态
	var snapshot FollowUp
	s.store.View(func(d *Data) { snapshot = *findFollowUp(d, id) })
	sendErr := s.mailer.Send(snapshot.ToEmail, snapshot.Subject, snapshot.Body)

	err = s.store.Update(func(d *Data) error {
		f := findFollowUp(d, id)
		if f == nil {
			return ErrNotFound
		}
		if sendErr != nil {
			// 失败保留原文（Subject/Body 不动），仅记录错误
			f.Status = StatusFailed
			f.LastError = sendErr.Error()
			return nil
		}
		t := time.Now()
		f.Status = StatusSent
		f.SentAt = &t
		f.LastError = ""
		f.Source = source // 记录最终来源
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.getFollowUp(id), sendErr
}

func (s *Service) getFollowUp(id string) *FollowUp {
	var out *FollowUp
	s.store.View(func(d *Data) {
		if f := findFollowUp(d, id); f != nil {
			cp := *f
			out = &cp
		}
	})
	return out
}
