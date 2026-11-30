package service

import (
	"sort"
	"time"

	"leadscore/internal/domain"
	"leadscore/internal/model"
)

// rescoreLocked 在已持有写锁时执行模型重算，判定漂移并记录原因。
func (s *Service) rescoreLocked(db *domain.DB, lead *domain.Lead, trigger, operator, note string) {
	oldScore := lead.Score
	newScore, factors := model.Score(lead.Attributes)
	reasons := diffReasons(lead.LastFactors, factors)
	lead.Score = newScore
	lead.LastFactors = factors

	delta := newScore - oldScore
	ev := domain.ScoreEvent{
		Score:    newScore,
		Delta:    delta,
		Trigger:  trigger,
		Reasons:  reasons,
		Note:     note,
		Operator: operator,
	}
	if abs(delta) >= db.Config.DriftThreshold {
		ev.Drift = true
		ev.Note = driftNote(note, delta, db.Config.DriftThreshold)
	}
	appendEvent(db, lead, ev)
}

// diffReasons 对比两次模型因子，按得分变化绝对值降序返回，作为漂移触发原因。
func diffReasons(old, cur []domain.FactorPoint) []domain.FactorPoint {
	oldMap := make(map[string]domain.FactorPoint, len(old))
	for _, f := range old {
		oldMap[f.Key] = f
	}
	out := make([]domain.FactorPoint, 0, len(cur))
	for _, f := range cur {
		prev := oldMap[f.Key]
		change := f.Points - prev.Points
		if change == 0 {
			continue
		}
		cp := f
		cp.Points = change
		cp.Detail = f.Detail + factorChangeText(prev.Points, f.Points)
		out = append(out, cp)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return abs(out[i].Points) > abs(out[j].Points)
	})
	return out
}

func factorChangeText(before, after int) string {
	sign := ""
	if after-before > 0 {
		sign = "+"
	}
	return "（" + itoa(before) + "→" + itoa(after) + "，" + sign + itoa(after-before) + " 分）"
}

func driftNote(base string, delta, threshold int) string {
	dir := "上升"
	if delta < 0 {
		dir = "下降"
	}
	return base + "；评分" + dir + " " + itoa(abs(delta)) +
		" 分，超过漂移阈值 " + itoa(threshold)
}

func normalizeSources(src []domain.Source, now time.Time) []domain.Source {
	if len(src) == 0 {
		return []domain.Source{{Name: "手动录入", FirstSeen: now}}
	}
	out := make([]domain.Source, len(src))
	for i, v := range src {
		if v.FirstSeen.IsZero() {
			v.FirstSeen = now
		}
		if v.Name == "" {
			v.Name = "未知来源"
		}
		out[i] = v
	}
	return out
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// itoa 避免额外引入 strconv 的小工具（保持文件依赖直观）。
func itoa(x int) string {
	if x == 0 {
		return "0"
	}
	neg := x < 0
	if neg {
		x = -x
	}
	var b [20]byte
	i := len(b)
	for x > 0 {
		i--
		b[i] = byte('0' + x%10)
		x /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
