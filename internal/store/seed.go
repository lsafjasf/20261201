package store

import (
	"time"

	"sourced-report/internal/report"
)

func seedReports(now time.Time) []*report.Report {
	first := &report.Report{
		ID:    "report-demo-city",
		Title: "城市更新与社区韧性：季度观察",
		Paragraphs: []report.Paragraph{
			{
				ID:   "p-demo-1",
				Text: "本季度城市更新项目更强调步行可达性与公共空间连续性，社区参与被纳入方案评审的前置环节 [1]。",
			},
			{
				ID:   "p-demo-2",
				Text: "交通评估显示，跨区通勤时间仍是居民最关心的指标；慢行网络改善对短途出行意愿影响明显 [2][3]。",
			},
			{
				ID:   "p-demo-3",
				Text: "综合访谈与公开材料，下一阶段应优先补齐社区级服务设施，并建立季度复盘机制 [1][4]。",
			},
		},
		Sources: []report.Source{
			{
				ID: "s-demo-1", Number: 1,
				Title:       "2026 年城市更新行动观察",
				URL:         "https://example.com/urban-renewal-2026",
				Publisher:   "城市研究观察站",
				PublishedAt: "2026-10-18",
				AccessedAt:  "2026-11-30",
				Note:        "样本为本地演示数据。",
			},
			{
				ID: "s-demo-2", Number: 2,
				Title:       "居民通勤与慢行网络调查",
				URL:         "https://example.com/commute-survey",
				Author:      "联合调研组",
				Publisher:   "社区发展中心",
				PublishedAt: "2026-09-22",
				AccessedAt:  "2026-11-30",
			},
			{
				ID: "s-demo-3", Number: 3,
				Title:       "城市交通年度数据摘要",
				URL:         "https://example.com/transport-data",
				Publisher:   "交通数据实验室",
				PublishedAt: "2026-08-05",
				AccessedAt:  "2026-11-29",
			},
		},
		CreatedAt: now.Add(-72 * time.Hour),
		UpdatedAt: now.Add(-2 * time.Hour),
	}
	report.Normalize(first)

	second := &report.Report{
		ID:    "report-demo-sources",
		Title: "来源缺口排查清单",
		Paragraphs: []report.Paragraph{
			{
				ID:   "p-demo-4",
				Text: "这份清单用于演示：编辑正文后，引用会自动重排；没有正文引用的来源会被清理 [1]。",
			},
		},
		Sources: []report.Source{
			{
				ID: "s-demo-4", Number: 1,
				Title:      "来源维护规范",
				URL:        "https://example.com/source-policy",
				Publisher:  "编辑部",
				AccessedAt: "2026-11-28",
			},
		},
		CreatedAt: now.Add(-24 * time.Hour),
		UpdatedAt: now.Add(-90 * time.Minute),
	}
	report.Normalize(second)
	return []*report.Report{first, second}
}
