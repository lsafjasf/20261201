package api

import (
	"time"

	"summaryapp/internal/model"
	"summaryapp/internal/store"
	"summaryapp/internal/summary"
)

// Service 汇总业务规则，供 HTTP handler 调用。
type Service struct {
	store *store.Store
}

func NewService(st *store.Store) *Service {
	return &Service{store: st}
}

func nowText() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// buildSummary 重新生成指定长度并执行事实与引用双重检查。
func buildSummary(body string, length model.SummaryLen) *model.Summary {
	content := summary.Generate(body, length)
	return &model.Summary{
		Length:    length,
		Content:   content,
		UpdatedAt: nowText(),
		Fact:      summary.CheckFact(body, content),
		Coverage:  summary.CheckCoverage(body, content),
	}
}

// EnsureSummaries 为缺失的长度初始化摘要（首次启动 / 数据迁移）。
func (s *Service) EnsureSummaries() error {
	article := s.store.Snapshot()
	missing := false
	for _, length := range model.AllLens() {
		if article.Summaries[length] == nil {
			missing = true
			break
		}
	}
	if !missing {
		return nil
	}
	return s.store.Mutate(func(a *model.Article, log func(model.OpKind, model.SummaryLen, string)) {
		for _, length := range model.AllLens() {
			if a.Summaries[length] == nil {
				a.Summaries[length] = buildSummary(a.Body, length)
				log(model.OpGenerate, length, "初始化 "+length.Label())
			}
		}
	})
}

// Regenerate 重算单个长度。锁定版本默认拒绝，需显式 force。
func (s *Service) Regenerate(length model.SummaryLen, force bool) (model.Article, error) {
	err := s.store.Mutate(func(a *model.Article, log func(model.OpKind, model.SummaryLen, string)) {
		current := a.Summaries[length]
		if current != nil && current.Locked && !force {
			return
		}
		fresh := buildSummary(a.Body, length)
		if current != nil {
			diff := summary.Diff(current.Content, fresh.Content)
			fresh.LastDiff = &diff
		}
		a.Summaries[length] = fresh
		log(model.OpGenerate, length, "重算 "+length.Label())
	})
	return s.store.Snapshot(), err
}

// UpdateBody 更新正文：仅重算未锁定摘要并附差异，锁定摘要标记过期。
func (s *Service) UpdateBody(title, body string) (model.Article, error) {
	err := s.store.Mutate(func(a *model.Article, log func(model.OpKind, model.SummaryLen, string)) {
		if title != "" {
			a.Title = title
		}
		a.Body = body
		a.UpdatedAt = nowText()
		log(model.OpBodyUpdate, "", "正文来源已更新")
		for _, length := range model.AllLens() {
			current := a.Summaries[length]
			fresh := buildSummary(body, length)
			if current == nil {
				a.Summaries[length] = fresh
				log(model.OpGenerate, length, "生成 "+length.Label())
				continue
			}
			if current.Locked {
				// 锁定内容不动，仅标记过期，校验仍按旧内容对新正文重跑以暴露风险。
				current.Stale = true
				current.Fact = summary.CheckFact(body, current.Content)
				current.Coverage = summary.CheckCoverage(body, current.Content)
				log(model.OpBodyUpdate, length, length.Label()+" 已锁定，标记为过期")
				continue
			}
			diff := summary.Diff(current.Content, fresh.Content)
			fresh.LastDiff = &diff
			fresh.Locked = false
			a.Summaries[length] = fresh
			if diff.Changed {
				log(model.OpBodyUpdate, length,
					length.Label()+" 已重算，新增 "+itoa(diff.Added)+" 字 / 删除 "+itoa(diff.Removed)+" 字")
			} else {
				log(model.OpBodyUpdate, length, length.Label()+" 重算后无差异")
			}
		}
	})
	return s.store.Snapshot(), err
}

// SetLock 锁定或解锁某个长度版本。
func (s *Service) SetLock(length model.SummaryLen, locked bool) (model.Article, error) {
	err := s.store.Mutate(func(a *model.Article, log func(model.OpKind, model.SummaryLen, string)) {
		target := a.Summaries[length]
		if target == nil {
			return
		}
		target.Locked = locked
		if !locked {
			target.Stale = false
		}
		kind := model.OpLock
		msg := "锁定 " + length.Label()
		if !locked {
			kind = model.OpUnlock
			msg = "解锁 " + length.Label()
		}
		log(kind, length, msg)
	})
	return s.store.Snapshot(), err
}

// SaveEdit 保存人工编辑，并对编辑后内容重跑双重检查。
func (s *Service) SaveEdit(length model.SummaryLen, content string) (model.Article, error) {
	err := s.store.Mutate(func(a *model.Article, log func(model.OpKind, model.SummaryLen, string)) {
		target := a.Summaries[length]
		if target == nil {
			return
		}
		diff := summary.Diff(target.Content, content)
		target.Content = content
		target.UpdatedAt = nowText()
		target.Stale = false
		target.LastDiff = &diff
		target.Fact = summary.CheckFact(a.Body, content)
		target.Coverage = summary.CheckCoverage(a.Body, content)
		log(model.OpEdit, length, "保存编辑，变更 "+itoa(diff.Added+diff.Removed)+" 字")
	})
	return s.store.Snapshot(), err
}

// Recheck 不保存内容，仅返回当前草稿的即时校验结果，供编辑中实时提示。
func (s *Service) Recheck(length model.SummaryLen, content string) (model.FactCheck, model.CitationCoverage) {
	article := s.store.Snapshot()
	return summary.CheckFact(article.Body, content), summary.CheckCoverage(article.Body, content)
}

// Compare 返回两个长度版本的并排内容及相互差异。
func (s *Service) Compare(left, right model.SummaryLen) CompareView {
	article := s.store.Snapshot()
	l := article.Summaries[left]
	r := article.Summaries[right]
	view := CompareView{LeftLength: left, RightLength: right}
	if l != nil {
		view.Left = *l
	}
	if r != nil {
		view.Right = *r
	}
	if l != nil && r != nil {
		view.LeftToRight = summary.Diff(l.Content, r.Content)
	}
	return view
}

// CompareView 比较视图响应。
type CompareView struct {
	LeftLength  model.SummaryLen `json:"leftLength"`
	RightLength model.SummaryLen `json:"rightLength"`
	Left        model.Summary    `json:"left"`
	Right       model.Summary    `json:"right"`
	LeftToRight model.DiffResult `json:"leftToRight"`
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	pos := len(buf)
	for v > 0 {
		pos--
		buf[pos] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}
