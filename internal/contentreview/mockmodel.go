package contentreview

import (
	"strings"
	"unicode"
)

type MockModel struct {
	info ModelInfo
}

func NewMockModel(info ModelInfo) *MockModel {
	return &MockModel{info: info}
}

func (m *MockModel) Info() ModelInfo {
	return m.info
}

type ModelSignals struct {
	Clickbait     int
	CasualTone    int
	Promotion     int
	VividAction   int
	DigitCount    int
	Exclamation   int
	QuestionMark  int
	ReadableScore int
	FirstSentence string
	Matched       map[string][]string
}

var clickbaitPhrases = []string{"震惊", "速看", "必看", "重磅", "炸裂", "绝了", "史上最", "惊呆", "疯传"}
var casualPhrases = []string{"宝子们", "姐妹们", "咱们", "搞起来", "手把手", "超简单", "一键", "冲鸭", "干货满满"}
var promotionPhrases = []string{"限时", "抢购", "最低价", "全网", "第一", "100%", "立即", "立减", "折扣", "免费", "年度最强", "错过"}
var vividPhrases = []string{"解锁", "拿下", "搞定", "避开", "实现", "掌握", "重建", "迁移", "拆解", "复盘"}

func (m *MockModel) Analyze(title, body string) ModelSignals {
	text := title + "\n" + body
	signals := ModelSignals{Matched: map[string][]string{}}
	signals.Clickbait = countPhrases(title, clickbaitPhrases, &signals, "clickbait")
	signals.CasualTone = countPhrases(text, casualPhrases, &signals, "casualTone")
	signals.Promotion = countPhrases(text, promotionPhrases, &signals, "promotion")
	signals.VividAction = countPhrases(title, vividPhrases, &signals, "vividAction")
	for _, r := range title {
		if unicode.IsDigit(r) {
			signals.DigitCount++
		}
	}
	for _, r := range title {
		switch r {
		case '!', '！':
			signals.Exclamation++
		case '?', '？':
			signals.QuestionMark++
		}
	}
	signals.FirstSentence = firstSentence(body, 72)
	signals.ReadableScore = readabilityScore(body)
	return signals
}

func countPhrases(text string, phrases []string, signals *ModelSignals, name string) int {
	count := 0
	for _, phrase := range phrases {
		if strings.Contains(text, phrase) {
			count++
			signals.Matched[name] = append(signals.Matched[name], phrase)
		}
	}
	return count
}

func firstSentence(body string, limit int) string {
	body = strings.TrimSpace(body)
	if body == "" {
		return ""
	}
	end := len([]rune(body))
	for index, r := range []rune(body) {
		if strings.ContainsRune("。！？!?；;\n", r) {
			end = index + 1
			break
		}
	}
	runes := []rune(body)[:end]
	if len(runes) > limit {
		runes = runes[:limit]
		return string(runes) + "…"
	}
	return string(runes)
}

func readabilityScore(body string) int {
	runes := []rune(strings.TrimSpace(body))
	if len(runes) == 0 {
		return 0
	}
	sentences := 1
	for _, r := range runes {
		if strings.ContainsRune("。！？!?；;\n", r) {
			sentences++
		}
	}
	average := len(runes) / sentences
	score := 100 - average/3
	if score < 0 {
		return 0
	}
	if score > 100 {
		return 100
	}
	return score
}
