package conflict

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"
)

var idCounter atomic.Int64

var authorityLevels = []AuthorityLevel{
	{Value: 5, Label: "制度基线"},
	{Value: 4, Label: "正式规范"},
	{Value: 3, Label: "部门指引"},
	{Value: 2, Label: "工作备忘"},
	{Value: 1, Label: "参考材料"},
}

func authorityLabel(value int) string {
	for _, level := range authorityLevels {
		if level.Value == value {
			return level.Label
		}
	}
	return "参考材料"
}

func Seed(now time.Time) *Database {
	now = now.UTC().Truncate(time.Minute)
	documents := []Document{
		seedDocument("doc-fin-travel", "差旅与住宿报销规范", "财务共享中心", "财务制度组", 5,
			"差旅住宿标准", "一线城市住宿标准为每人每晚不超过 650 元，凭发票实报实销；超标部分需提前取得分管负责人书面批准。",
			[]string{
				"一线城市住宿标准为每人每晚不超过 600 元，凭发票实报实销。",
				"一线城市住宿标准为每人每晚不超过 620 元，凭发票实报实销，超标需负责人审批。",
				"一线城市住宿标准为每人每晚不超过 650 元，凭发票实报实销；超标部分需提前取得分管负责人书面批准。",
			}, now.AddDate(0, 0, -2)),
		seedDocument("doc-admin-travel", "行政出差安排指引", "行政服务部", "行政运营组", 3,
			"差旅住宿标准", "北京、上海出差住宿按每人每晚 800 元包干，不再另行报销住宿发票。",
			[]string{"北京、上海出差住宿按每人每晚 800 元包干，不再另行报销住宿发票。"},
			now.AddDate(0, 0, -19)),
		seedDocument("doc-hr-remote", "混合办公制度（2026 版）", "人力资源部", "员工体验组", 5,
			"远程办公额度", "正式员工每自然月可申请 4 天远程办公，需提前 2 个工作日提交，由直属负责人审批。",
			[]string{
				"正式员工每月可申请 2 天远程办公，由直属负责人审批。",
				"正式员工每自然月可申请 3 天远程办公，需提前 1 个工作日提交。",
				"正式员工每自然月可申请 4 天远程办公，需提前 2 个工作日提交。",
				"正式员工每自然月可申请 4 天远程办公，需提前 2 个工作日提交，由直属负责人审批。",
			}, now.AddDate(0, 0, -8)),
		seedDocument("doc-tech-remote", "技术中心远程办公细则", "技术中心", "工程管理组", 4,
			"远程办公额度", "技术中心成员每周可远程办公 2 天，按周批量审批，不再占用月度额度。",
			[]string{
				"技术中心成员每周可远程办公 2 天，按周批量审批。",
				"技术中心成员每周可远程办公 2 天，按周批量审批，不再占用月度额度。",
			}, now.AddDate(0, 0, -10)),
		seedDocument("doc-sec-log", "生产审计日志管理办法", "信息安全部", "安全治理组", 5,
			"审计日志留存", "生产环境审计日志在线保存 180 天，归档后保留 3 年，任何提前清理须走变更审批。",
			[]string{
				"生产环境审计日志在线保存 180 天，到期自动归档。",
				"生产环境审计日志在线保存 180 天，归档后保留 3 年，任何提前清理须走变更审批。",
			}, now.AddDate(0, 0, -13)),
		seedDocument("doc-ops-log", "运维日志管理手册", "基础架构部", "平台运维组", 4,
			"审计日志留存", "运维日志默认保留 90 天，到期由平台自动清理；如需延长，请在工单中注明。",
			[]string{
				"运维日志默认保留 60 天，到期由平台自动清理。",
				"运维日志默认保留 90 天，到期由平台自动清理。",
				"运维日志默认保留 90 天，到期由平台自动清理；如需延长，请在工单中注明。",
			}, now.AddDate(0, 0, -11)),
		seedDocument("doc-admin-visitor", "访客接待规范", "行政服务部", "行政运营组", 3,
			"访客登记", "访客须在前台出示有效身份证件，并由接待人完成访客系统登记。",
			[]string{
				"访客须在前台出示有效身份证件，并由接待人完成访客系统登记。",
				"访客须在前台出示有效身份证件，并由接待人完成访客系统登记。",
			}, now.AddDate(0, 0, -19)),
		seedDocument("doc-security-visitor", "园区出入安全说明", "园区安保", "安保管理处", 4,
			"访客登记", "所有访客由接待人提前在访客系统登记，到访时在前台核验有效身份证件。",
			[]string{"所有访客由接待人提前在访客系统登记，到访时在前台核验有效身份证件。"},
			now.AddDate(0, 0, -16)),
	}

	docByID := make(map[string]Document, len(documents))
	for _, doc := range documents {
		docByID[doc.ID] = doc
	}

	conflicts := []Conflict{
		makeSeedConflict("cf-travel", docByID["doc-fin-travel"], docByID["doc-admin-travel"],
			now.AddDate(0, 0, -21), 88, "同一主题下出现「650 元实报实销」与「800 元包干」两种住宿口径。"),
		makeSeedConflict("cf-remote", docByID["doc-hr-remote"], docByID["doc-tech-remote"],
			now.AddDate(0, 0, -10), 84, "月度额度与周度额度同时出现，适用范围可能重叠。"),
		makeSeedConflict("cf-log", docByID["doc-sec-log"], docByID["doc-ops-log"],
			now.AddDate(0, 0, -14), 91, "同一类生产日志出现 180 天与 90 天两种留存周期。"),
		makeSeedConflict("cf-visitor", docByID["doc-admin-visitor"], docByID["doc-security-visitor"],
			now.AddDate(0, 0, -6), 62, "同主题内分别强调现场核验与提前登记，文本存在差异。"),
	}

	travel := &conflicts[0]
	travel.Status = StatusReopened
	travel.UpdatedAt = nowRFC3339(now.AddDate(0, 0, -2))
	travel.History = []HistoryEvent{
		seedEvent("ev-travel-1", now.AddDate(0, 0, -21), "系统", "detected", "系统检测到主题候选", "保留双方原文，等待人工复核。", "", "", StatusPending),
		seedEvent("ev-travel-2", now.AddDate(0, 0, -17), "林岚", "confirmed", "确认存在口径冲突", "", "两版规则同时生效，报销与行政执行口径不一致。", StatusPending, StatusConfirmed),
		seedEvent("ev-travel-3", now.AddDate(0, 0, -2), "系统", "reopened", "来源版本更新，结论重新打开", "财务规范从 v2 更新至 v3，双方快照已刷新。", "结论需要基于最新来源重新复核。", StatusConfirmed, StatusReopened),
	}

	confirmed := &conflicts[2]
	confirmed.Status = StatusConfirmed
	confirmed.UpdatedAt = nowRFC3339(now.AddDate(0, 0, -8))
	confirmed.History = []HistoryEvent{
		seedEvent("ev-log-1", now.AddDate(0, 0, -14), "系统", "detected", "系统检测到主题候选", "保留双方原文，等待人工复核。", "", "", StatusPending),
		seedEvent("ev-log-2", now.AddDate(0, 0, -8), "周屿", "confirmed", "确认存在留存周期冲突", "", "安全制度与运维手册均在生产日志范围内，周期口径需要统一。", StatusPending, StatusConfirmed),
	}

	merged := &conflicts[3]
	merged.Status = StatusFalsePositive
	merged.UpdatedAt = nowRFC3339(now.AddDate(0, 0, -5))
	merged.History = []HistoryEvent{
		seedEvent("ev-visitor-1", now.AddDate(0, 0, -6), "系统", "detected", "系统检测到主题候选", "保留双方原文，等待人工复核。", "", "", StatusPending),
		seedEvent("ev-visitor-2", now.AddDate(0, 0, -5), "宋禾", "false_positive", "标记为误报", "", "两段表述可同时成立：一段强调提前登记，一段强调现场核验。", StatusPending, StatusFalsePositive),
	}

	return &Database{SchemaVersion: 1, Documents: documents, Conflicts: conflicts}
}

func seedDocument(id, title, source, owner string, authority int, topic, current string, historical []string, updatedAt time.Time) Document {
	versions := make([]DocumentVersion, 0, len(historical))
	for index, text := range historical {
		versionTime := updatedAt.AddDate(0, 0, -len(historical)+index+1)
		versions = append(versions, DocumentVersion{
			Number: index + 1, Topic: topic, Text: text, UpdatedAt: nowRFC3339(versionTime),
		})
	}
	return Document{
		ID: id, Title: title, Source: source, Owner: owner,
		Authority: authority, AuthorityLabel: authorityLabel(authority),
		Topic: topic, Text: current, CurrentVersion: len(versions),
		UpdatedAt: nowRFC3339(updatedAt), Versions: versions,
	}
}

func makeSeedConflict(id string, left, right Document, openedAt time.Time, confidence int, reason string) Conflict {
	pairKey := makePairKey(left.ID, right.ID, left.Topic)
	return Conflict{
		ID: id, PairKey: pairKey, Topic: left.Topic, Status: StatusPending,
		QueuePriority: max(left.Authority, right.Authority), Confidence: confidence,
		ModelReason: reason, Left: claimFromDocument(left), Right: claimFromDocument(right),
		OpenedAt: nowRFC3339(openedAt), UpdatedAt: nowRFC3339(openedAt),
		History: []HistoryEvent{
			seedEvent(id+"-detected", openedAt, "系统", "detected", "系统检测到主题候选",
				"保留双方原文，等待人工复核。", "", "", StatusPending),
		},
	}
}

func seedEvent(id string, at time.Time, actor, action, label, detail, note, from, to string) HistoryEvent {
	return HistoryEvent{
		ID: id, At: nowRFC3339(at), Actor: actor, Action: action, Label: label,
		Detail: detail, Note: note, FromStatus: from, ToStatus: to,
	}
}

func claimFromDocument(doc Document) Claim {
	return Claim{
		DocumentID: doc.ID, Title: doc.Title, Source: doc.Source, Owner: doc.Owner,
		Authority: doc.Authority, AuthorityLabel: doc.AuthorityLabel,
		Version: doc.CurrentVersion, UpdatedAt: doc.UpdatedAt, Topic: doc.Topic, Text: doc.Text,
	}
}

func makePairKey(leftID, rightID, topic string) string {
	if leftID > rightID {
		leftID, rightID = rightID, leftID
	}
	return strings.Join([]string{normalizeTopic(topic), leftID, rightID}, "::")
}

func newID(prefix string, now time.Time) string {
	return fmt.Sprintf("%s-%d-%d", prefix, now.UnixNano(), idCounter.Add(1))
}
