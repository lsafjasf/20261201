package mockmodel

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"callnotes/internal/domain"
)

var (
	timedLine    = regexp.MustCompile(`^\s*\[?((?:\d{1,2}:)?\d{1,2}:\d{2})(?:\.\d+)?\]?\s*([^:：]{1,20})\s*[:：]\s*(.+)$`)
	plainLine    = regexp.MustCompile(`^\s*([^:：]{1,20})\s*[:：]\s*(.+)$`)
	amount       = regexp.MustCompile(`[0-9０-９]+(?:\.[0-9]+)?\s*(?:万|千|元|块)`)
	dateLike     = regexp.MustCompile(`(?:[0-9]{1,2}\s*月|[0-9]{1,2}\s*[日号]|周[一二三四五六日天])`)
	absoluteDate = regexp.MustCompile(`[0-9]{1,2}\s*月\s*[0-9]{1,2}\s*[日号]`)
)

type keywordRule struct {
	word   string
	weight int
}

var rules = map[domain.FieldKey][]keywordRule{
	domain.FieldNeeds: {
		{"需要", 3}, {"希望", 2}, {"想要", 2}, {"需求", 3}, {"解决", 2},
		{"支持", 2}, {"实现", 1}, {"功能", 1}, {"导出", 2}, {"对账", 3},
		{"审批", 2}, {"流程", 1}, {"门店", 2}, {"数据", 1}, {"系统", 1},
	},
	domain.FieldObjection: {
		{"但是", 2}, {"不过", 2}, {"担心", 3}, {"顾虑", 3}, {"异议", 3},
		{"太贵", 3}, {"价格高", 3}, {"竞品", 3}, {"比较", 1}, {"问题", 2},
		{"风险", 2}, {"不行", 2}, {"再看看", 2}, {"预算不够", 3}, {"复杂", 1},
	},
	domain.FieldBudget: {
		{"预算", 4}, {"报价", 3}, {"费用", 3}, {"成本", 2}, {"价格", 2},
		{"万元", 4}, {"元/年", 4}, {"元/月", 4}, {"折扣", 2}, {"采购", 1},
	},
	domain.FieldTimeline: {
		{"本周", 3}, {"下周", 3}, {"月底", 4}, {"月初", 4}, {"季度", 3},
		{"年底", 3}, {"今天", 2}, {"明天", 3}, {"后天", 3}, {"尽快", 2},
		{"之前", 2}, {"时间", 1}, {"计划", 1}, {"上线", 2},
	},
	domain.FieldNextAction: {
		{"安排", 3}, {"发送", 3}, {"发一份", 3}, {"发给", 3}, {"演示", 3},
		{"试用", 3}, {"拜访", 3}, {"联系", 2}, {"回电", 3}, {"确认", 2},
		{"跟进", 3}, {"提供", 2}, {"准备", 1}, {"对接", 2}, {"开会", 2},
	},
}

type sentenceSpan struct {
	text  string
	start int
	end   int
}

type candidate struct {
	field      domain.FieldKey
	value      string
	score      int
	segment    domain.Segment
	start, end int
}

func ParseTranscript(filename, content string) ([]domain.Segment, error) {
	content = strings.TrimSpace(strings.ReplaceAll(content, "\r\n", "\n"))
	if content == "" {
		return nil, errors.New("转写内容不能为空")
	}
	if strings.HasPrefix(content, "[") || strings.HasPrefix(content, "{") {
		if segments, ok := parseJSON(content); ok {
			return segments, nil
		}
	}

	lines := strings.Split(content, "\n")
	segments := make([]domain.Segment, 0, len(lines))
	lastSpeaker := "客户"
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		start, speaker, text, ok := parseLine(line)
		if !ok {
			speaker = lastSpeaker
			text = line
		}
		if speaker != "" {
			lastSpeaker = speaker
		}
		index := len(segments)
		if start < 0 {
			start = index * 14000
		}
		duration := 3000 + len([]rune(text))*90
		segments = append(segments, domain.Segment{
			ID:      fmt.Sprintf("s%d", index+1),
			Speaker: speaker,
			StartMs: start,
			EndMs:   start + duration,
			Text:    text,
		})
	}
	if len(segments) == 0 {
		return nil, errors.New("没有解析到可用的转写片段")
	}
	return segments, nil
}

func parseLine(line string) (int, string, string, bool) {
	if match := timedLine.FindStringSubmatch(line); match != nil {
		return clockToMs(match[1]), strings.TrimSpace(match[2]), strings.TrimSpace(match[3]), true
	}
	if match := plainLine.FindStringSubmatch(line); match != nil {
		speaker := strings.TrimSpace(match[1])
		if strings.Contains(speaker, " ") && len([]rune(speaker)) > 8 {
			return -1, "", "", false
		}
		return -1, speaker, strings.TrimSpace(match[2]), true
	}
	return -1, "", "", false
}

func clockToMs(value string) int {
	parts := strings.Split(value, ":")
	total := 0
	for _, part := range parts {
		number, _ := strconv.Atoi(part)
		total = total*60 + number
	}
	return total * 1000
}

func parseJSON(content string) ([]domain.Segment, bool) {
	var rows []struct {
		ID      string `json:"id"`
		Speaker string `json:"speaker"`
		StartMs int    `json:"startMs"`
		EndMs   int    `json:"endMs"`
		Text    string `json:"text"`
	}
	if err := json.Unmarshal([]byte(content), &rows); err != nil || len(rows) == 0 {
		return nil, false
	}
	segments := make([]domain.Segment, 0, len(rows))
	for index, row := range rows {
		if strings.TrimSpace(row.Text) == "" {
			continue
		}
		if row.ID == "" {
			row.ID = fmt.Sprintf("s%d", index+1)
		}
		if row.Speaker == "" {
			row.Speaker = "说话人"
		}
		if row.EndMs <= row.StartMs {
			row.EndMs = row.StartMs + 3000 + len([]rune(row.Text))*90
		}
		segments = append(segments, domain.Segment{
			ID: row.ID, Speaker: row.Speaker, StartMs: row.StartMs, EndMs: row.EndMs, Text: row.Text,
		})
	}
	return segments, len(segments) > 0
}

func Extract(segments []domain.Segment, version int) []domain.Field {
	fields := domain.EmptyFields()
	candidates := make([]candidate, 0)
	for _, segment := range segments {
		for _, span := range splitSentences(segment.Text) {
			for _, key := range domain.FieldOrder {
				score := scoreSentence(key, span.text)
				if score > 0 {
					candidates = append(candidates, candidate{
						field: key, value: span.text, score: score, segment: segment,
						start: span.start, end: span.end,
					})
				}
			}
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].score > candidates[j].score
	})

	for index := range fields {
		key := fields[index].Key
		for _, item := range candidates {
			if item.field != key {
				continue
			}
			evidence := buildEvidence(item, version)
			fields[index] = domain.NewField(key, item.value, domain.SourceModel,
				confidence(item.score), &evidence)
			break
		}
	}
	return fields
}

func scoreSentence(key domain.FieldKey, text string) int {
	score := 0
	for _, rule := range rules[key] {
		if strings.Contains(text, rule.word) {
			score += rule.weight
		}
	}
	if key == domain.FieldBudget && amount.MatchString(text) {
		score += 4
	}
	if key == domain.FieldTimeline && dateLike.MatchString(text) {
		score += 3
	}
	if key == domain.FieldTimeline && absoluteDate.MatchString(text) {
		score += 8
	}
	if key == domain.FieldNextAction {
		score += 2
	}
	if key == domain.FieldNeeds && strings.Contains(text, "？") {
		score--
	}
	return score
}

func confidence(score int) float64 {
	value := 0.64 + float64(score)*0.035
	if value > 0.97 {
		value = 0.97
	}
	return float64(int(value*100)) / 100
}

func buildEvidence(item candidate, version int) domain.Evidence {
	runeLength := utf8.RuneCountInString(item.segment.Text)
	duration := item.segment.EndMs - item.segment.StartMs
	startRatio, endRatio := 0.0, 1.0
	if runeLength > 0 {
		startRatio = float64(item.start) / float64(runeLength)
		endRatio = float64(item.end) / float64(runeLength)
	}
	return domain.Evidence{
		SegmentID: item.segment.ID,
		Speaker:   item.segment.Speaker,
		Quote:     item.value,
		StartRune: item.start,
		EndRune:   item.end,
		StartMs:   item.segment.StartMs + int(float64(duration)*startRatio),
		EndMs:     item.segment.StartMs + int(float64(duration)*endRatio),
		Version:   version,
	}
}

func splitSentences(text string) []sentenceSpan {
	runes := []rune(text)
	spans := make([]sentenceSpan, 0)
	start := 0
	for index, r := range runes {
		if !strings.ContainsRune("。！？!?；;\n", r) {
			continue
		}
		if span, ok := trimmedSpan(runes, start, index+1); ok {
			spans = append(spans, span)
		}
		start = index + 1
	}
	if span, ok := trimmedSpan(runes, start, len(runes)); ok {
		spans = append(spans, span)
	}
	return spans
}

func trimmedSpan(runes []rune, start, end int) (sentenceSpan, bool) {
	for start < end && unicode.IsSpace(runes[start]) {
		start++
	}
	for end > start && unicode.IsSpace(runes[end-1]) {
		end--
	}
	if start >= end {
		return sentenceSpan{}, false
	}
	return sentenceSpan{text: string(runes[start:end]), start: start, end: end}, true
}
