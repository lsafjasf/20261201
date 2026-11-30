package main

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

type ParsedComplaint struct {
	Customer   string
	Channel    string
	Content    string
	OccurredAt time.Time
}

type importJSONItem struct {
	Customer   string `json:"customer"`
	CustomerZH string `json:"客户"`
	Channel    string `json:"channel"`
	ChannelZH  string `json:"渠道"`
	Content    string `json:"content"`
	ContentZH  string `json:"投诉内容"`
	Title      string `json:"title"`
	TitleZH    string `json:"标题"`
	Date       string `json:"date"`
	DateZH     string `json:"日期"`
	Time       string `json:"time"`
	TimeZH     string `json:"时间"`
	OccurredAt string `json:"occurred_at"`
	CreatedAt  string `json:"created_at"`
}

func parseImports(content, format string, now time.Time) ([]ParsedComplaint, error) {
	content = strings.TrimPrefix(content, "\ufeff")
	content = strings.TrimSpace(content)
	if content == "" {
		return nil, errors.New("导入内容为空")
	}
	if utf8.RuneCountInString(content) > 500_000 {
		return nil, errors.New("单次导入内容不能超过 50 万字")
	}

	format = strings.ToLower(strings.TrimSpace(format))
	if format == "auto" || format == "" {
		if strings.HasPrefix(content, "[") || strings.HasPrefix(content, "{") {
			format = "json"
		} else {
			format = "csv"
		}
	}

	var records []ParsedComplaint
	var err error
	switch format {
	case "json":
		records, err = parseJSONImports(content, now)
	case "csv", "tsv", "txt":
		records, err = parseDelimitedImports(content, now, format)
	default:
		err = fmt.Errorf("不支持的导入格式: %s", format)
	}
	if err != nil {
		return nil, err
	}
	for i := range records {
		records[i].Content = strings.TrimSpace(records[i].Content)
		records[i].Customer = strings.TrimSpace(records[i].Customer)
		records[i].Channel = strings.TrimSpace(records[i].Channel)
		if records[i].Customer == "" {
			records[i].Customer = "匿名客户"
		}
		if records[i].Channel == "" {
			records[i].Channel = "导入"
		}
		if records[i].OccurredAt.IsZero() {
			records[i].OccurredAt = now
		}
	}
	filtered := records[:0]
	for _, record := range records {
		if record.Content == "" || utf8.RuneCountInString(record.Content) < 3 {
			continue
		}
		filtered = append(filtered, record)
	}
	if len(filtered) == 0 {
		return nil, errors.New("没有识别到有效投诉，请检查内容列和时间格式")
	}
	if len(filtered) > 500 {
		return nil, errors.New("单次最多导入 500 条投诉")
	}
	return filtered, nil
}

func parseJSONImports(content string, now time.Time) ([]ParsedComplaint, error) {
	var items []importJSONItem
	if strings.HasPrefix(content, "[") {
		if err := json.Unmarshal([]byte(content), &items); err != nil {
			return nil, fmt.Errorf("JSON 格式错误: %w", err)
		}
	} else {
		var wrapper struct {
			Complaints []importJSONItem `json:"complaints"`
		}
		if err := json.Unmarshal([]byte(content), &wrapper); err == nil && wrapper.Complaints != nil {
			items = wrapper.Complaints
		} else {
			var single importJSONItem
			if err := json.Unmarshal([]byte(content), &single); err != nil {
				return nil, fmt.Errorf("JSON 格式错误: %w", err)
			}
			items = []importJSONItem{single}
		}
	}

	result := make([]ParsedComplaint, 0, len(items))
	for _, item := range items {
		body := firstNonEmpty(item.Content, item.ContentZH, item.Title, item.TitleZH)
		dateText := firstNonEmpty(item.OccurredAt, item.CreatedAt, item.Date, item.DateZH, item.Time, item.TimeZH)
		result = append(result, ParsedComplaint{
			Customer:   firstNonEmpty(item.Customer, item.CustomerZH),
			Channel:    firstNonEmpty(item.Channel, item.ChannelZH),
			Content:    body,
			OccurredAt: parseImportTime(dateText, now),
		})
	}
	return result, nil
}

func parseDelimitedImports(content string, now time.Time, format string) ([]ParsedComplaint, error) {
	if format == "txt" || looksLikePlainLines(content) {
		return parsePlainLines(content, now), nil
	}

	delimiter := ','
	if format == "tsv" {
		delimiter = '\t'
	} else if tabCount := strings.Count(firstLine(content), "\t"); tabCount > strings.Count(firstLine(content), ",") {
		delimiter = '\t'
	}
	reader := csv.NewReader(strings.NewReader(content))
	reader.Comma = delimiter
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	reader.TrimLeadingSpace = true
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("CSV 解析失败: %w", err)
	}
	if len(rows) == 0 {
		return nil, errors.New("CSV 内容为空")
	}

	headers := make([]string, len(rows[0]))
	for i, header := range rows[0] {
		headers[i] = normalizeHeader(header)
	}
	index := headerIndex(headers)
	if index.content < 0 {
		return nil, errors.New("CSV 缺少“投诉内容”列，建议使用：客户,渠道,投诉内容,时间")
	}
	if len(rows) > 501 {
		return nil, errors.New("单次最多导入 500 条投诉")
	}

	result := make([]ParsedComplaint, 0, len(rows)-1)
	for _, row := range rows[1:] {
		if rowIsEmpty(row) {
			continue
		}
		record := ParsedComplaint{
			Content:    cell(row, index.content),
			Customer:   cell(row, index.customer),
			Channel:    cell(row, index.channel),
			OccurredAt: parseImportTime(cell(row, index.date), now),
		}
		result = append(result, record)
	}
	return result, nil
}

func parsePlainLines(content string, now time.Time) []ParsedComplaint {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	result := make([]ParsedComplaint, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(strings.TrimLeft(line, "-*0123456789.、 "))
		if line == "" {
			continue
		}
		result = append(result, ParsedComplaint{Content: line, OccurredAt: now})
	}
	return result
}

type headerFields struct {
	content  int
	customer int
	channel  int
	date     int
}

func headerIndex(headers []string) headerFields {
	result := headerFields{content: -1, customer: -1, channel: -1, date: -1}
	for i, header := range headers {
		switch {
		case result.content < 0 && containsAny(header, "投诉内容", "内容", "问题描述", "反馈内容", "content", "complaint", "description", "title", "标题"):
			result.content = i
		case result.customer < 0 && containsAny(header, "客户", "用户", "姓名", "customer", "user", "name"):
			result.customer = i
		case result.channel < 0 && containsAny(header, "渠道", "来源", "channel", "source"):
			result.channel = i
		case result.date < 0 && containsAny(header, "时间", "日期", "occurred", "created", "date", "time"):
			result.date = i
		}
	}
	return result
}

func looksLikePlainLines(content string) bool {
	first := firstLine(content)
	if !strings.Contains(first, ",") && !strings.Contains(first, "\t") {
		return true
	}
	cells := strings.Split(first, ",")
	if strings.Contains(first, "\t") {
		cells = strings.Split(first, "\t")
	}
	headers := make([]string, len(cells))
	for i, cell := range cells {
		headers[i] = normalizeHeader(cell)
	}
	return headerIndex(headers).content < 0
}

func normalizeHeader(value string) string {
	return strings.ToLower(strings.TrimSpace(strings.TrimPrefix(value, "\ufeff")))
}

func containsAny(value string, candidates ...string) bool {
	for _, candidate := range candidates {
		if strings.Contains(value, candidate) {
			return true
		}
	}
	return false
}

func firstLine(content string) string {
	line, _, _ := strings.Cut(content, "\n")
	return line
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func cell(row []string, index int) string {
	if index < 0 || index >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[index])
}

func rowIsEmpty(row []string) bool {
	for _, value := range row {
		if strings.TrimSpace(value) != "" {
			return false
		}
	}
	return true
}

func parseImportTime(value string, fallback time.Time) time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	layouts := []string{
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
		"2006/01/02 15:04:05",
		"2006/01/02 15:04",
		"2006/01/02",
		"2006.01.02",
		"01/02/2006",
	}
	for _, layout := range layouts {
		if parsed, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return parsed
		}
	}
	return fallback
}

func csvTemplate() string {
	return "客户,渠道,投诉内容,时间\n张女士,电话,收到的商品外包装破损且缺少配件,2026-11-28 10:20\n李先生,在线客服,退款申请提交一周仍未处理,2026-11-29 14:05"
}
