package main

import (
	"fmt"
	"strings"
)

// 本地 mock 模型：对单条信号做确定性评分，输出等级、置信度和理由。
// 真实场景可替换为远程模型调用，接口保持不变。
type MockModel struct{}

type Verdict struct {
	Level      string
	Confidence float64
	Reason     string
}

var negativeWords = []string{"不考虑", "预算砍", "暂停", "竞品", "太贵", "推迟", "流失", "投诉", "失败", "放弃"}
var positiveWords = []string{"满意", "推进", "签约", "认可", "预算到位", "下周演示", "合作愉快", "加急"}

func (MockModel) Evaluate(sig *Signal) Verdict {
	switch sig.Type {
	case SigCommGap:
		switch {
		case sig.Days > 21:
			return Verdict{LevelHigh, 0.9, fmt.Sprintf("已 %d 天未与客户沟通，超过 21 天高危阈值", sig.Days)}
		case sig.Days > 10:
			return Verdict{LevelMedium, 0.75, fmt.Sprintf("已 %d 天未与客户沟通，超过 10 天预警阈值", sig.Days)}
		default:
			return Verdict{LevelLow, 0.6, fmt.Sprintf("沟通间隔 %d 天，处于正常范围", sig.Days)}
		}
	case SigTodoOverdue:
		switch {
		case sig.Days > 7 || sig.Count >= 3:
			return Verdict{LevelHigh, 0.85, fmt.Sprintf("%d 项待办逾期最长达 %d 天，关键动作严重滞后", sig.Count, sig.Days)}
		case sig.Days > 2 || sig.Count >= 1:
			return Verdict{LevelMedium, 0.7, fmt.Sprintf("%d 项待办逾期 %d 天，跟进节奏出现拖延", sig.Count, sig.Days)}
		default:
			return Verdict{LevelLow, 0.6, "待办基本按期完成"}
		}
	case SigStageRegress:
		if sig.Count >= 2 {
			return Verdict{LevelHigh, 0.95, fmt.Sprintf("阶段回退 %d 级，客户决策链可能发生重大变化", sig.Count)}
		}
		return Verdict{LevelMedium, 0.8, "阶段回退 1 级，需确认退回原因"}
	case SigFeedback:
		text := sig.Text
		for _, w := range negativeWords {
			if strings.Contains(text, w) {
				return Verdict{LevelHigh, 0.8, fmt.Sprintf("客户反馈包含消极关键词「%s」", w)}
			}
		}
		for _, w := range positiveWords {
			if strings.Contains(text, w) {
				return Verdict{LevelLow, 0.8, fmt.Sprintf("客户反馈包含积极关键词「%s」", w)}
			}
		}
		return Verdict{LevelMedium, 0.5, "客户反馈情绪中性，建议人工研判"}
	}
	return Verdict{LevelMedium, 0.5, "未知信号类型，默认中风险"}
}
