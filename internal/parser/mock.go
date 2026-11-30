// Package parser 提供本地 mock 简历解析模型：不依赖任何外部服务。
package parser

import (
	"encoding/json"
	"errors"
	"strings"

	"resumereview/internal/model"
)

const Name = "mock-parser-v1"

var aliases = map[string]string{
	"name":       "name",
	"姓名":         "name",
	"email":      "email",
	"邮箱":         "email",
	"电子邮件":       "email",
	"phone":      "phone",
	"电话":         "phone",
	"手机":         "phone",
	"headline":   "headline",
	"求职意向":       "headline",
	"职位":         "headline",
	"location":   "location",
	"所在地":        "location",
	"城市":         "location",
	"skills":     "skills",
	"技能":         "skills",
	"summary":    "summary",
	"个人简介":       "summary",
	"简介":         "summary",
	"experience": "experience",
	"工作经历":       "experience",
	"经历":         "experience",
}

// Resume 是 mock 模型的解析结果，缺省字段统一填空串以便逐字段对齐。
type Resume struct {
	Values map[string]string
	Parser string
}

// Parse 模拟解析模型：先尝试 JSON，失败则按 "字段名: 值" 的纯文本逐行解析。
func Parse(raw string) (*Resume, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, errors.New("简历内容为空")
	}

	values := make(map[string]string)
	if strings.HasPrefix(trimmed, "{") {
		var payload map[string]string
		if err := json.Unmarshal([]byte(trimmed), &payload); err != nil {
			return nil, errors.New("JSON 简历解析失败: " + err.Error())
		}
		for k, v := range payload {
			if key, ok := aliases[strings.ToLower(strings.TrimSpace(k))]; ok {
				values[key] = strings.TrimSpace(v)
			}
		}
	} else {
		for _, line := range strings.Split(raw, "\n") {
			idx := strings.Index(line, ":")
			if idx < 0 {
				idx = strings.Index(line, "：")
			}
			if idx < 0 {
				continue
			}
			delimLen := 1
			if strings.HasPrefix(line[idx:], "：") {
				delimLen = len("：")
			}
			label := strings.ToLower(strings.TrimSpace(line[:idx]))
			value := strings.TrimSpace(line[idx+delimLen:])
			if key, ok := aliases[label]; ok {
				values[key] = value
			}
		}
	}

	for _, key := range model.FieldKeys {
		if _, ok := values[key]; !ok {
			values[key] = ""
		}
	}
	if values["name"] == "" {
		return nil, errors.New("解析结果缺少姓名字段，无法对齐到同一人")
	}
	return &Resume{Values: values, Parser: Name}, nil
}
