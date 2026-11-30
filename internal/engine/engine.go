package engine

import (
	"fmt"
	"time"

	"freshness/internal/domain"
)

// Engine 是纯本地的 mock 规则引擎，不依赖任何外部服务。
type Engine struct {
	rules   domain.Rules
	sources map[string]domain.Source
}

func New(rules domain.Rules, sources []domain.Source) *Engine {
	src := make(map[string]domain.Source, len(sources))
	for _, s := range sources {
		src[s.ID] = s
	}
	return &Engine{rules: rules, sources: src}
}

func (e *Engine) SetSources(sources []domain.Source) {
	src := make(map[string]domain.Source, len(sources))
	for _, s := range sources {
		src[s.ID] = s
	}
	e.sources = src
}

// parse 解析 RFC3339 日期，失败返回零值。
func parse(v string) time.Time {
	t, _ := time.Parse(time.RFC3339, v)
	return t
}

func daysBetween(from, to time.Time) int {
	if from.IsZero() || to.IsZero() {
		return 0
	}
	return int(to.Sub(from).Hours() / 24)
}

// datePart 安全地取 RFC3339 字符串的 YYYY-MM-DD 部分。
func datePart(iso string) string {
	if len(iso) >= 10 {
		return iso[:10]
	}
	return iso
}

// detectDrift 检查来源文件是否在条目引用之后发布了新版本。
func (e *Engine) detectDrift(entry domain.Entry) []string {
	var notes []string
	for _, ref := range entry.Sources {
		cur, ok := e.sources[ref.SourceID]
		if !ok {
			continue
		}
		if cur.Version != ref.CitedVersion {
			notes = append(notes, fmt.Sprintf(
				"来源《%s》已从 %s 更新至 %s（%s）",
				ref.Title, ref.CitedVersion, cur.Version, cur.VersionTime))
		}
	}
	return notes
}

// autoScore 综合引用次数、下次复核日、来源版本与创建日期（弱信号）打分。
func (e *Engine) autoScore(entry domain.Entry, now time.Time) (int, []domain.Factor, string) {
	r := e.rules
	score := r.ScoreBase
	factors := make([]domain.Factor, 0, 4)

	// 1) 下次复核日：最强的时间信号。
	nextReview := parse(entry.NextReviewAt)
	switch {
	case !nextReview.IsZero() && !nextReview.After(now):
		score -= r.ScoreReviewDue
		factors = append(factors, domain.Factor{
			Name: "next_review", Score: -r.ScoreReviewDue,
			Detail: fmt.Sprintf("已到/超过下次复核日 %s", datePart(entry.NextReviewAt)),
		})
	case daysBetween(now, nextReview) <= r.ReviewWarnDays:
		score -= r.ScoreReviewSoon
		factors = append(factors, domain.Factor{
			Name: "next_review", Score: -r.ScoreReviewSoon,
			Detail: fmt.Sprintf("距下次复核日 %s 不足 %d 天", datePart(entry.NextReviewAt), r.ReviewWarnDays),
		})
	default:
		factors = append(factors, domain.Factor{
			Name: "next_review", Score: 0,
			Detail: fmt.Sprintf("下次复核日 %s 尚远", datePart(entry.NextReviewAt)),
		})
	}

	// 2) 引用次数：被广泛引用说明结论更可靠。
	switch {
	case entry.CitationCount >= r.ScoreCitationStrong:
		score += r.ScoreCitationBonus
		factors = append(factors, domain.Factor{
			Name: "citations", Score: r.ScoreCitationBonus,
			Detail: fmt.Sprintf("引用 %d 次，达到高引用阈值", entry.CitationCount),
		})
	case entry.CitationCount <= r.ScoreCitationWeak:
		score -= r.ScoreCitationPenalty
		factors = append(factors, domain.Factor{
			Name: "citations", Score: -r.ScoreCitationPenalty,
			Detail: fmt.Sprintf("仅 %d 次引用，佐证不足", entry.CitationCount),
		})
	default:
		factors = append(factors, domain.Factor{
			Name: "citations", Score: 0,
			Detail: fmt.Sprintf("引用 %d 次，处于中间区间", entry.CitationCount),
		})
	}

	// 3) 创建日期仅作弱信号：很旧的条目小幅扣分，不能单独决定状态。
	created := parse(entry.CreatedAt)
	age := daysBetween(created, now)
	if age >= r.AgeOldDays {
		score -= r.ScoreAgePenalty
		factors = append(factors, domain.Factor{
			Name: "age", Score: -r.ScoreAgePenalty,
			Detail: fmt.Sprintf("创建已 %d 天（超过 %d 天），仅作弱信号", age, r.AgeOldDays),
		})
	} else {
		factors = append(factors, domain.Factor{
			Name: "age", Score: 0,
			Detail: fmt.Sprintf("创建 %d 天，未达老化阈值", age),
		})
	}

	// 4) 来源版本因子（真正漂移在最高优先级处理，这里只记录是否仍对齐）。
	if len(e.detectDrift(entry)) == 0 {
		factors = append(factors, domain.Factor{
			Name: "source_version", Score: 0,
			Detail: "引用的来源版本均为最新",
		})
	} else {
		factors = append(factors, domain.Factor{
			Name: "source_version", Score: 0,
			Detail: "存在来源版本漂移，按最高优先级处理",
		})
	}

	var status string
	switch {
	case score >= r.FreshAtLeast:
		status = domain.StatusFresh
	case score >= r.ReviewAtLeast:
		status = domain.StatusReview
	default:
		status = domain.StatusStale
	}
	reason := fmt.Sprintf("自动评分 %d 分：%s", score, classifyText(status))
	return score, factors, reason
}

func classifyText(status string) string {
	switch status {
	case domain.StatusFresh:
		return "判定为最新"
	case domain.StatusReview:
		return "判定为待复核"
	default:
		return "判定为可能过期"
	}
}

// Evaluate 按「来源漂移 > 人工确认 > 自动规则」的优先级判定条目状态。
func (e *Engine) Evaluate(entry domain.Entry, now time.Time) domain.Evaluation {
	ev := domain.Evaluation{EntryID: entry.ID}

	// 优先级 1：来源文件更新 -> 重开结论，人工确认同时失效。
	drift := e.detectDrift(entry)
	driftResolved := entry.Manual != nil && entry.Manual.Active && entry.Manual.ResolvedDrift
	if len(drift) > 0 && !driftResolved {
		ev.Status = domain.StatusReview
		ev.Trigger = domain.TriggerSourceDrift
		ev.Reopened = true
		ev.DriftNote = drift
		ev.Score, ev.Factors, _ = e.autoScore(entry, now)
		ev.Reason = "来源文件已更新，结论重新打开并转入待复核（人工确认已失效）"
		return ev
	}

	// 优先级 2：仍在有效期内的人工确认，优先于自动判断。
	if entry.Manual != nil && entry.Manual.Active && !entry.Manual.Superseded {
		validUntil := parse(entry.Manual.ValidUntil)
		if !validUntil.IsZero() && validUntil.After(now) {
			ev.Score, ev.Factors, _ = e.autoScore(entry, now)
			ev.Trigger = domain.TriggerManual
			ev.DriftNote = drift
			if entry.Manual.Decision == domain.ManualExpire {
				ev.Status = domain.StatusStale
				ev.Reason = fmt.Sprintf("人工确认标记为过期，有效期至 %s", datePart(entry.Manual.ValidUntil))
			} else {
				ev.Status = domain.StatusFresh
				ev.Reason = fmt.Sprintf("人工确认仍然有效，有效期至 %s，优先于自动判断", datePart(entry.Manual.ValidUntil))
			}
			if driftResolved {
				ev.Reason += "；人工复核已覆盖本次来源更新，下一次来源更新会再次重开"
			}
			return ev
		}
		// 人工确认已过期：落入自动规则，并在因子中说明。
	}

	// 优先级 3：自动规则。
	ev.Score, ev.Factors, ev.Reason = e.autoScore(entry, now)
	ev.Status = mapStatus(ev.Score, e.rules)
	ev.Trigger = domain.TriggerAuto
	return ev
}

func mapStatus(score int, r domain.Rules) string {
	switch {
	case score >= r.FreshAtLeast:
		return domain.StatusFresh
	case score >= r.ReviewAtLeast:
		return domain.StatusReview
	default:
		return domain.StatusStale
	}
}
