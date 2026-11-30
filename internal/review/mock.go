package review

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"
)

type Reviewer interface {
	Review(ctx context.Context, task Task) ([]Finding, error)
}

type MockReviewer struct {
	Delay time.Duration
}

type findingTemplate struct {
	File        string
	Line        int
	Severity    string
	Title       string
	Description string
	Suggestion  string
}

var mockFindingTemplates = []findingTemplate{
	{
		File:        "internal/review/worker.go",
		Line:        68,
		Severity:    "high",
		Title:       "状态落盘失败时可能留下不一致结果",
		Description: "审查结论更新与持久化不在同一成功路径中，写入失败后页面展示的状态可能与刷新后重新读取的结果不一致。",
		Suggestion:  "先完成原子写入，再发布新的任务状态；写入失败时保留原状态并允许 worker 重试。",
	},
	{
		File:        "internal/review/store.go",
		Line:        132,
		Severity:    "high",
		Title:       "并发确认操作可能互相覆盖",
		Description: "问题状态的读取和写回之间缺少针对单个问题的条件更新，多个页面同时操作时后一次写入可能覆盖前一次结论。",
		Suggestion:  "在存储层锁内定位问题并完成决策校验，同时让重复提交保持幂等。",
	},
	{
		File:        "internal/httpapi/server.go",
		Line:        91,
		Severity:    "medium",
		Title:       "创建任务接口缺少请求体上限",
		Description: "处理 JSON 请求前没有限制请求体大小，异常客户端可以提交超大输入并占用额外内存。",
		Suggestion:  "使用 http.MaxBytesReader 限制请求体，并拒绝未知 JSON 字段和多余内容。",
	},
	{
		File:        "web/app.js",
		Line:        196,
		Severity:    "medium",
		Title:       "轮询失败后应继续刷新进度",
		Description: "一次临时网络错误可能终止当前轮询链，任务完成和逐条处理的结果无法自动反映到页面。",
		Suggestion:  "在轮询中捕获单次错误并安排下一次刷新，页面隐藏时可降低轮询频率。",
	},
	{
		File:        "README.md",
		Line:        42,
		Severity:    "low",
		Title:       "本地运行与数据目录说明不完整",
		Description: "文档未说明默认监听地址、JSON 数据文件位置和重启后的恢复行为，复核部署时容易遗漏持久化目录。",
		Suggestion:  "补充启动命令、环境变量、数据文件路径以及备份恢复说明。",
	},
}

func (m MockReviewer) Review(ctx context.Context, task Task) ([]Finding, error) {
	if m.Delay > 0 {
		timer := time.NewTimer(m.Delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
		}
	}

	seed := sha256.Sum256([]byte(task.Repository + "\n" + task.Branch + "\n" + task.Baseline))
	findings := make([]Finding, 0, len(mockFindingTemplates))
	for i, template := range mockFindingTemplates {
		prefix := fmt.Sprintf("mock-[%s@%s]", shortRevision(task.Branch), shortRevision(task.Baseline))
		findings = append(findings, Finding{
			File:        template.File,
			Line:        template.Line + int(seed[i])%17,
			Severity:    template.Severity,
			Title:       template.Title,
			Description: prefix + " " + template.Description,
			Suggestion:  template.Suggestion,
			Decision:    DecisionPending,
		})
	}
	return findings, nil
}

func shortRevision(value string) string {
	const limit = 12
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}
