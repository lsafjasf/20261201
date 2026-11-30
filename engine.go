package main

import (
	"sort"
	"time"
)

// DimensionView 是一个信号维度的评估结果。
// 新旧信号结论矛盾时 Conflict=true，Signals 按发生时间排序并列展示，
// 不取最高风险，由销售人工研判。
type DimensionView struct {
	Type     string   `json:"type"`
	Name     string   `json:"name"`
	Conflict bool     `json:"conflict"`
	Level    string   `json:"level"` // 冲突时为空字符串
	Signals  []Signal `json:"signals"`
}

// Assessment 是一次风险综合评估结果（读取时实时计算，阶段变化后自然重算）。
type Assessment struct {
	OppID       string          `json:"oppId"`
	Stage       string          `json:"stage"`
	Overall     string          `json:"overall"` // low|medium|high|conflict|none
	HasConflict bool            `json:"hasConflict"`
	Dimensions  []DimensionView `json:"dimensions"`
	ComputedAt  time.Time       `json:"computedAt"`
}

var dimensionOrder = []string{SigCommGap, SigTodoOverdue, SigStageRegress, SigFeedback}

// assess 综合活跃与已确认信号，按维度分组并检测冲突。
func assess(opp Opportunity, signals []Signal) Assessment {
	byType := map[string][]Signal{}
	for _, sig := range signals {
		if sig.OppID != opp.ID {
			continue
		}
		// 已处置/已忽略的信号不再参与评估，但保留在时间线中
		if sig.Status == SigDisposed || sig.Status == SigDismissed {
			continue
		}
		byType[sig.Type] = append(byType[sig.Type], sig)
	}

	a := Assessment{
		OppID:      opp.ID,
		Stage:      opp.Stage,
		Overall:    "none",
		ComputedAt: time.Now(),
	}
	best := 0
	for _, typ := range dimensionOrder {
		sigs := byType[typ]
		if len(sigs) == 0 {
			continue
		}
		sort.SliceStable(sigs, func(i, j int) bool {
			return sigs[i].OccurredAt.Before(sigs[j].OccurredAt)
		})
		dv := DimensionView{Type: typ, Name: DimensionNames[typ], Signals: sigs}

		levels := map[string]bool{}
		for _, sig := range sigs {
			levels[sig.Level] = true
		}
		if len(levels) > 1 {
			// 新旧信号矛盾：并列展示，不取最高风险
			dv.Conflict = true
			a.HasConflict = true
		} else {
			for lvl := range levels {
				dv.Level = lvl
			}
			if r := levelRank(dv.Level); r > best {
				best = r
			}
		}
		a.Dimensions = append(a.Dimensions, dv)
	}

	switch best {
	case 3:
		a.Overall = LevelHigh
	case 2:
		a.Overall = LevelMedium
	case 1:
		a.Overall = LevelLow
	}
	// 存在冲突维度时整体标记为 conflict，提示需要人工研判
	if a.HasConflict {
		a.Overall = "conflict"
	}
	return a
}

// signalsOf 返回某商机的全部信号，按发生时间升序。
func signalsOf(data Data, oppID string) []Signal {
	var out []Signal
	for _, sig := range data.Signals {
		if sig.OppID == oppID {
			out = append(out, sig)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].OccurredAt.Before(out[j].OccurredAt)
	})
	return out
}

func dispositionsOf(data Data, oppID string) []Disposition {
	var out []Disposition
	for _, d := range data.Dispositions {
		if d.OppID == oppID {
			out = append(out, d)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].At.Before(out[j].At)
	})
	return out
}
