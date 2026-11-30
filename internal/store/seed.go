package store

import (
	"time"

	"content-calendar/internal/model"
)

// seedTasks builds the local mock dataset used when data/calendar.json
// does not exist yet.
func seedTasks() (map[string]*model.Task, []string) {
	now := time.Now().UTC()
	rows := []model.Task{
		{
			ID: "T001", Title: "冬季新品主视觉素材", Type: model.TypeAsset,
			Status: model.StatusDone, Activity: "冬季新品发布", Owner: "林薇",
			PlannedDate: "2026-12-01", OriginalDate: "2026-12-01",
			Tags: []string{"视觉", "新品"}, Note: "主图与详情页切图",
		},
		{
			ID: "T002", Title: "冬季新品文案审批", Type: model.TypeApproval,
			Status: model.StatusInProgress, Activity: "冬季新品发布", Owner: "陈立",
			PlannedDate: "2026-12-02", OriginalDate: "2026-12-02",
			Dependencies: []string{"T001"}, Tags: []string{"文案"},
		},
		{
			ID: "T003", Title: "冬季新品社媒发布", Type: model.TypePublishing,
			Status: model.StatusDelayed, Activity: "冬季新品发布", Owner: "赵远",
			Channel: "社媒", PlannedDate: "2026-12-04", OriginalDate: "2026-12-04",
			Dependencies: []string{"T002"}, Tags: []string{"社媒"},
			Note: "等待文案审批完成",
		},
		{
			ID: "T004", Title: "冬季新品直播活动", Type: model.TypeCampaign,
			Status: model.StatusPlanned, Activity: "冬季新品发布", Owner: "赵远",
			PlannedDate: "2026-12-05", OriginalDate: "2026-12-05",
			Dependencies: []string{"T003"}, Tags: []string{"直播"},
		},
		{
			ID: "T005", Title: "会员日推送（人工锁定）", Type: model.TypePublishing,
			Status: model.StatusPlanned, Activity: "会员日", Owner: "孙琪",
			Channel: "App Push", PlannedDate: "2026-12-08", OriginalDate: "2026-12-08",
			LockedDate: "2026-12-08", Tags: []string{"推送"},
			Note: "市场部锁定，不可自动改期",
		},
		{
			ID: "T006", Title: "会员日素材包", Type: model.TypeAsset,
			Status: model.StatusInProgress, Activity: "会员日", Owner: "林薇",
			PlannedDate: "2026-12-03", OriginalDate: "2026-12-03",
			Tags: []string{"视觉"},
		},
		{
			ID: "T007", Title: "会员日合规审批", Type: model.TypeApproval,
			Status: model.StatusPlanned, Activity: "会员日", Owner: "陈立",
			PlannedDate: "2026-12-04", OriginalDate: "2026-12-04",
			Dependencies: []string{"T006"},
		},
		{
			ID: "T008", Title: "会员日落地页上线", Type: model.TypePublishing,
			Status: model.StatusPlanned, Activity: "会员日", Owner: "周凯",
			Channel: "官网", PlannedDate: "2026-12-07", OriginalDate: "2026-12-07",
			Dependencies: []string{"T007", "T005"},
		},
		{
			ID: "T009", Title: "年度回顾视频素材", Type: model.TypeAsset,
			Status: model.StatusPlanned, Activity: "年度回顾", Owner: "林薇",
			PlannedDate: "2026-12-10", OriginalDate: "2026-12-10",
			Tags: []string{"视频"},
		},
		{
			ID: "T010", Title: "年度回顾视频终审", Type: model.TypeApproval,
			Status: model.StatusPlanned, Activity: "年度回顾", Owner: "陈立",
			PlannedDate: "2026-12-11", OriginalDate: "2026-12-11",
			Dependencies: []string{"T009"},
		},
		{
			ID: "T011", Title: "年度回顾全渠道发布", Type: model.TypePublishing,
			Status: model.StatusPlanned, Activity: "年度回顾", Owner: "赵远",
			Channel: "全渠道", PlannedDate: "2026-12-14", OriginalDate: "2026-12-14",
			Dependencies: []string{"T010"}, Tags: []string{"视频", "全渠道"},
		},
	}
	m := map[string]*model.Task{}
	order := make([]string, 0, len(rows))
	for i := range rows {
		t := rows[i]
		if t.Dependencies == nil {
			t.Dependencies = []string{}
		}
		if t.Tags == nil {
			t.Tags = []string{}
		}
		t.UpdatedAt = now
		m[t.ID] = &t
		order = append(order, t.ID)
	}
	return m, order
}
