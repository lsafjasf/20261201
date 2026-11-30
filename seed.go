package main

import (
	"fmt"
	"sort"
	"time"
)

type seedTopicSpec struct {
	variants    []string
	offsetsHour []int
	tenantShift int
	deptShift   int
}

func seedData(model *MockModel, now time.Time) StoreData {
	specs := []seedTopicSpec{
		{
			variants: []string{
				"如何导出报表？", "报表怎么导出", "报表导出的入口在哪", "Excel 报表怎么下载",
				"数据报表能导成 CSV 吗", "导出按钮点了没反应", "月度报表在哪里下载",
			},
			offsetsHour: []int{3, 18, 36, 60, 84, 120, 180, 300, 500, 1000, 1800},
			tenantShift: 0, deptShift: 0,
		},
		{
			variants: []string{
				"如何开具发票？", "发票在哪里开", "能开电子发票吗", "发票抬头可以修改吗",
				"开票失败怎么办", "专票需要提供什么资料",
			},
			offsetsHour: []int{5, 30, 70, 140, 260, 480, 900, 1500},
			tenantShift: 1, deptShift: 1,
		},
		{
			variants: []string{
				"退款多久到账？", "退的钱什么时候能到", "退款进度在哪里看",
				"退款失败怎么处理", "原路退回要几天",
			},
			offsetsHour: []int{8, 44, 96, 170, 330, 600, 1300},
			tenantShift: 2, deptShift: 2,
		},
		{
			variants: []string{
				"登录验证码收不到怎么办？", "一直登不进去", "验证码输错几次账号被锁了",
				"换了手机登录失败", "登录链接过期了怎么办",
			},
			offsetsHour: []int{12, 40, 110, 210, 410, 850},
			tenantShift: 3, deptShift: 3,
		},
		{
			variants: []string{
				"如何给成员分配权限？", "成员角色怎么设置", "管理员权限能收回吗",
				"为什么子账号看不到数据", "权限边界在哪里看",
			},
			offsetsHour: []int{20, 72, 140, 290, 720},
			tenantShift: 1, deptShift: 1,
		},
		{
			variants: []string{
				"如何批量导入数据？", "导入模板在哪里下载", "Excel 导入一直报错",
				"一次最多能导入多少条", "导入的数据不完整",
			},
			offsetsHour: []int{24, 90, 160, 380, 780},
			tenantShift: 2, deptShift: 2,
		},
		{
			variants: []string{
				"如何查询物流进度？", "发货了但是查不到物流", "运单号在哪里看",
				"物流停滞三天怎么办",
			},
			offsetsHour: []int{200, 280, 420, 850},
			tenantShift: 0, deptShift: 0,
		},
		{
			variants: []string{
				"优惠券可以叠加使用吗？", "两张折扣券能一起用吗", "满减券为什么用不了",
				"优惠券过期还能补发吗",
			},
			offsetsHour: []int{15, 100, 260, 620},
			tenantShift: 3, deptShift: 3,
		},
		{
			variants: []string{
				"API 调用被限流怎么办？", "接口老是返回 429", "调用频率上限是多少",
			},
			offsetsHour: []int{30, 210, 760},
			tenantShift: 1, deptShift: 4,
		},
		{
			variants: []string{
				"看板指标是怎么计算的？", "转化率数据对不上", "统计口径在哪里看",
			},
			offsetsHour: []int{4, 28, 152},
			tenantShift: 3, deptShift: 0,
		},
		{
			variants: []string{
				"如何关闭自动续费？", "套餐到期会自己扣费吗", "续费后能改套餐吗",
			},
			offsetsHour: []int{50, 300, 1100},
			tenantShift: 2, deptShift: 5,
		},
	}

	data := StoreData{Version: 1}
	evidenceIndex := 0
	for specIndex, spec := range specs {
		evidenceByTopic := make(map[string][]Evidence)
		for localIndex, hours := range spec.offsetsHour {
			question := spec.variants[localIndex%len(spec.variants)]
			classification := model.Classify(question)
			topicIndex := -1
			for i := range data.Topics {
				if data.Topics[i].Signature == classification.Signature {
					topicIndex = i
					break
				}
			}
			if topicIndex < 0 {
				data.Topics = append(data.Topics, Topic{
					ID: fmt.Sprintf("GAP-%04d", len(data.Topics)+1), Signature: classification.Signature,
					CanonicalIntent: classification.Intent, RepresentativeQuestion: cleanDisplayQuestion(question),
					Status: statusOpen,
				})
				topicIndex = len(data.Topics) - 1
			}
			askedAt := now.Add(-time.Duration(hours) * time.Hour)
			evidence := Evidence{
				ID:         fmt.Sprintf("EVI-%03d", evidenceIndex+1),
				TopicID:    data.Topics[topicIndex].ID,
				Tenant:     tenantDefs[(specIndex+spec.tenantShift+localIndex)%len(tenantDefs)],
				Department: departmentDefs[(specIndex+spec.deptShift+localIndex)%len(departmentDefs)],
				Channel:    channelDefs[(specIndex+localIndex)%len(channelDefs)],
				Session:    fmt.Sprintf("SES-%02d-%03d", specIndex+1, localIndex+1),
				Question:   cleanDisplayQuestion(question),
				AskedAt:    askedAt, IngestedAt: askedAt,
			}
			data.Evidence = append(data.Evidence, evidence)
			evidenceByTopic[evidence.TopicID] = append(evidenceByTopic[evidence.TopicID], evidence)
			evidenceIndex++
		}

		for j := len(data.Topics) - 1; j >= 0; j-- {
			if _, ok := evidenceByTopic[data.Topics[j].ID]; !ok {
				continue
			}
			items := evidenceByTopic[data.Topics[j].ID]
			sort.Slice(items, func(a, b int) bool { return items[a].AskedAt.Before(items[b].AskedAt) })
			createdAt := items[0].AskedAt
			updatedAt := items[len(items)-1].AskedAt
			topic := &data.Topics[j]
			topic.CreatedAt = createdAt
			topic.UpdatedAt = updatedAt
			topic.RepresentativeQuestion = chooseRepresentative(data.Evidence, topic.ID)
			data.Events = append(data.Events, TopicEvent{
				ID: fmt.Sprintf("EVT-%03d", len(data.Events)+1), TopicID: topic.ID, Type: "created",
				Actor: "本地 Mock 模型", Detail: "识别为新知识缺口 · " + topic.CanonicalIntent, At: createdAt,
			})
		}
	}

	now = now.Truncate(time.Second)
	for i := range data.Topics {
		topic := &data.Topics[i]
		switch topic.Signature {
		case "intent:logistics":
			ignoredAt := now.Add(-72 * time.Hour)
			topic.Status = statusIgnored
			topic.IgnoredAt = timePtr(ignoredAt)
			topic.IgnoredBy = "客服主管"
			topic.IgnoreReason = "已有帮助中心文档"
			topic.UpdatedAt = ignoredAt
			data.Events = append(data.Events, TopicEvent{
				ID: fmt.Sprintf("EVT-%03d", len(data.Events)+1), TopicID: topic.ID, Type: "ignored",
				Actor: "客服主管", Detail: "忽略主题：已有帮助中心文档", At: ignoredAt,
			})
		case "intent:export-report":
			ignoredAt := now.Add(-10 * 24 * time.Hour)
			reopenedAt := now.Add(-2 * 24 * time.Hour)
			topic.IgnoredAt = timePtr(ignoredAt)
			topic.IgnoredBy = "知识运营"
			topic.IgnoreReason = "等待产品排期"
			topic.ReopenedAt = timePtr(reopenedAt)
			topic.ReopenCount = 1
			topic.UpdatedAt = reopenedAt
			data.Events = append(data.Events,
				TopicEvent{ID: fmt.Sprintf("EVT-%03d", len(data.Events)+1), TopicID: topic.ID, Type: "ignored", Actor: "知识运营", Detail: "忽略主题：等待产品排期", At: ignoredAt},
				TopicEvent{ID: fmt.Sprintf("EVT-%03d", len(data.Events)+2), TopicID: topic.ID, Type: "reopened", Actor: "自动规则 · 新证据", Detail: "已忽略主题收到新证据，自动恢复跟踪", At: reopenedAt},
			)
		case "intent:subscription":
			ignoredAt := now.Add(-2 * time.Hour)
			topic.Status = statusIgnored
			topic.IgnoredAt = timePtr(ignoredAt)
			topic.IgnoredBy = "产品负责人"
			topic.IgnoreReason = "等待新版计费中心上线"
			topic.UpdatedAt = ignoredAt
			data.Events = append(data.Events, TopicEvent{
				ID: fmt.Sprintf("EVT-%03d", len(data.Events)+1), TopicID: topic.ID, Type: "ignored",
				Actor: "产品负责人", Detail: "忽略主题：等待新版计费中心上线", At: ignoredAt,
			})
		}
	}

	sort.Slice(data.Evidence, func(i, j int) bool { return data.Evidence[i].AskedAt.Before(data.Evidence[j].AskedAt) })
	sort.Slice(data.Events, func(i, j int) bool { return data.Events[i].At.Before(data.Events[j].At) })
	return data
}
