package store

import (
	"fmt"

	"callnotes/internal/domain"
	"callnotes/internal/mockmodel"
)

func DemoCalls() []domain.Call {
	firstV1 := transcriptText(`[00:03] 销售：周总您好，今天想再确认一下华岭多门店对账的需求。
[00:10] 客户：我们现在 28 家门店都用表格对账，月底要花三天，希望能自动汇总，还能按区域导出。
[00:23] 客户：不过我们比较担心和现有 ERP 的对接，IT 那边可能没有太多人力。
[00:35] 销售：可以先提供标准接口文档，由实施顾问协助完成第一轮映射。
[00:45] 客户：预算方面，今年信息化预算大概 12 万元，采购流程需要走三家比价。
[00:57] 销售：明白。我下周安排一次技术演示，把 ERP 对接方案一起过一遍。
[01:08] 客户：可以，最好 12 月 5 日之前给我们一份报价单和试用账号。`)
	firstV2 := transcriptText(`[00:02] 销售：周总您好，今天想再确认一下华岭多门店对账的需求。
[00:09] 客户：我们现在 32 家门店都用表格对账，月底要花三天，希望能自动汇总，还能按区域导出。
[00:21] 客户：不过我们比较担心和现有 ERP 的对接，IT 那边可能没有太多人力。
[00:33] 销售：理解。我们可以先提供标准接口文档，由实施顾问协助完成第一轮映射。
[00:44] 客户：预算方面，今年信息化预算大概 15 万元，采购流程需要走三家比价。
[00:56] 销售：明白。下周三前我安排一次技术演示，把 ERP 对接方案一起过一遍。
[01:08] 客户：可以，最好 12 月 12 日之前给我们一份报价单和试用账号。
[01:19] 销售：好的，我明天发出会议纪要和试用环境，下周三前给到正式报价。`)
	secondV1 := transcriptText(`[00:04] 销售：林总，上次演示后您这边对试用还有哪些顾虑？
[00:11] 客户：功能上没问题，主要是权限配置太细，担心上线后管理员操作复杂。
[00:23] 客户：我们希望先让两个项目组试用，能把周报和工时数据导出。
[00:34] 销售：可以，我这边先提供简化权限模板和 14 天试用环境。
[00:43] 客户：时间上争取月底完成评估，预算还没有最终批，大概 8 万以内。
[00:54] 销售：收到，我明天发试用账号和权限模板，下周一再和您确认评估范围。`)

	firstFields := mockmodel.Extract(firstV2, 2)
	stampFields(firstFields, "2026-11-30T08:40:00Z")
	lockBudget(&firstFields)
	first := domain.Call{
		ID: "call-hualing-01", Title: "多门店对账二期沟通",
		Customer: "周敏", Company: "华岭零售", Owner: "陈昊",
		CreatedAt: "2026-11-24T02:10:00Z", UpdatedAt: "2026-11-30T08:42:00Z",
		CurrentVersion: 2, Fields: firstFields,
		Versions: []domain.TranscriptVersion{
			{Number: 1, Filename: "华岭零售-对账需求-v1.txt", UploadedAt: "2026-11-24T02:10:00Z", Segments: firstV1},
			{Number: 2, Filename: "华岭零售-对账需求-v2.txt", UploadedAt: "2026-11-30T08:40:00Z", Segments: firstV2},
		},
		Audit: []domain.AuditEntry{
			{ID: 1, At: "2026-11-24T02:11:00Z", Type: "extract", Message: "本地模型完成首次提取，识别 5 个字段", Version: 1},
			{ID: 2, At: "2026-11-30T08:40:00Z", Type: "version", Message: "上传 v2 转写，更新 5 个未锁定字段", Version: 2},
			{ID: 3, At: "2026-11-30T08:41:00Z", Type: "edit", FieldKey: domain.FieldBudget, Message: "人工修正「预算」，来源已标记为人工", Version: 2},
			{ID: 4, At: "2026-11-30T08:42:00Z", Type: "lock", FieldKey: domain.FieldBudget, Message: "锁定「预算」，后续转写更新将跳过该字段", Version: 2},
		},
	}

	secondFields := mockmodel.Extract(secondV1, 1)
	stampFields(secondFields, "2026-11-29T06:20:00Z")
	second := domain.Call{
		ID: "call-chengchuan-02", Title: "试用方案与权限评估",
		Customer: "林哲", Company: "澄川科技", Owner: "陈昊",
		CreatedAt: "2026-11-29T06:20:00Z", UpdatedAt: "2026-11-29T06:21:00Z",
		CurrentVersion: 1, Fields: secondFields,
		Versions: []domain.TranscriptVersion{
			{Number: 1, Filename: "澄川科技-试用沟通.txt", UploadedAt: "2026-11-29T06:20:00Z", Segments: secondV1},
		},
		Audit: []domain.AuditEntry{
			{ID: 1, At: "2026-11-29T06:21:00Z", Type: "extract", Message: "本地模型完成首次提取，识别 5 个字段", Version: 1},
		},
	}
	return []domain.Call{first, second}
}

func transcriptText(text string) []domain.Segment {
	segments, err := mockmodel.ParseTranscript("demo.txt", text)
	if err != nil {
		panic(fmt.Sprintf("demo transcript: %v", err))
	}
	return segments
}

func lockBudget(fields *[]domain.Field) {
	for index := range *fields {
		field := &(*fields)[index]
		if field.Key != domain.FieldBudget {
			continue
		}
		field.Value = "年度预算 15 万元，需走三家比价采购审批"
		field.Source = domain.SourceManual
		field.Locked = true
		field.Revision = 2
		field.UpdatedAt = "2026-11-30T08:42:00Z"
		field.UpdatedBy = "陈昊"
	}
}

func stampFields(fields []domain.Field, at string) {
	for index := range fields {
		fields[index].UpdatedAt = at
	}
}
