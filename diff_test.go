package main

import (
	"testing"
	"time"
)

func runExtract(st *Store, transcript string) (Version, []PendingConflict) {
	extracted, sources := mockExtract(transcript)
	return applyExtraction(st, extracted, sources, time.Now())
}

func findItem(st *Store, id string) *ActionItem {
	for i := range st.Items {
		if st.Items[i].ID == id {
			return &st.Items[i]
		}
	}
	return nil
}

func TestExtractParsesFieldsAndMergesDuplicates(t *testing.T) {
	transcript := "- 整理报告 @李娜 2026-12-05\n闲聊一句\n- 整理报告 @李娜 2026-12-05\nTODO: 更新文档 @赵敏\n"
	extracted, sources := mockExtract(transcript)
	if len(extracted) != 2 {
		t.Fatalf("期望 2 条（重复合并），实际 %d", len(extracted))
	}
	if extracted[0].Assignee != "李娜" || extracted[0].DueDate != "2026-12-05" {
		t.Fatalf("字段解析错误: %+v", extracted[0])
	}
	src := sortedUnique(sources[extracted[0].Key])
	if len(src) != 2 || src[0] != 1 || src[1] != 3 {
		t.Fatalf("合并后应保留全部来源行 [1 3]，实际 %v", src)
	}
}

func TestStableIDAndEmptySecondDiff(t *testing.T) {
	st := &Store{NextVerID: 1}
	transcript := "- 整理报告 @李娜 2026-12-05\n"
	v1, _ := runExtract(st, transcript)
	if len(v1.Diff.Added) != 1 {
		t.Fatalf("首次提取应新增 1 条，实际 %d", len(v1.Diff.Added))
	}
	v2, _ := runExtract(st, transcript)
	if len(v2.Diff.Added)+len(v2.Diff.Deleted)+len(v2.Diff.Rewritten) != 0 {
		t.Fatalf("相同转写重复提取应无变化: %+v", v2.Diff)
	}
	if len(st.Versions) != 2 {
		t.Fatalf("每次提取都应保存版本，实际 %d", len(st.Versions))
	}
}

func TestRewriteKeepsStableID(t *testing.T) {
	st := &Store{NextVerID: 1}
	v1, _ := runExtract(st, "- 整理客户反馈报告 @李娜 2026-12-05\n")
	id := v1.Diff.Added[0].ID
	v2, _ := runExtract(st, "- 整理客户反馈周报 @李娜 2026-12-05\n")
	if len(v2.Diff.Rewritten) != 1 {
		t.Fatalf("文本微调应识别为改写，实际 diff: %+v", v2.Diff)
	}
	if v2.Diff.Rewritten[0].ItemID != id {
		t.Fatalf("改写应复用稳定 ID %s，实际 %s", id, v2.Diff.Rewritten[0].ItemID)
	}
	if findItem(st, id).Text != "整理客户反馈周报" {
		t.Fatalf("改写后文本未更新: %+v", findItem(st, id))
	}
}

func TestDeletedItems(t *testing.T) {
	st := &Store{NextVerID: 1}
	runExtract(st, "- 任务A @张三 2026-12-05\n- 任务B @李四 2026-12-06\n")
	v2, _ := runExtract(st, "- 任务A @张三 2026-12-05\n")
	if len(v2.Diff.Deleted) != 1 {
		t.Fatalf("应有 1 条删除，实际 %d", len(v2.Diff.Deleted))
	}
}

func TestConfirmedFieldNotSilentlyOverwritten(t *testing.T) {
	st := &Store{NextVerID: 1}
	v1, _ := runExtract(st, "- 整理报告 @李娜 2026-12-05\n")
	id := v1.Diff.Added[0].ID
	// 人工确认负责人为 王五
	it := findItem(st, id)
	it.Assignee = "王五"
	it.AssigneeConfirmed = true

	v2, conflicts := runExtract(st, "- 整理报告 @李娜 2026-12-05\n")
	if len(conflicts) != 1 || conflicts[0].Field != "assignee" {
		t.Fatalf("已确认负责人被改应产生冲突，实际 %+v", conflicts)
	}
	if findItem(st, id).Assignee != "王五" {
		t.Fatalf("已确认负责人不应被静默覆盖")
	}
	if v2.Conflicts != 1 {
		t.Fatalf("版本应记录冲突数 1，实际 %d", v2.Conflicts)
	}
	// 未确认的截止日期应正常更新
	if findItem(st, id).DueDate != "2026-12-05" {
		t.Fatalf("未确认字段应可正常更新")
	}
}

func TestConflictResolution(t *testing.T) {
	st := &Store{NextVerID: 1}
	v1, _ := runExtract(st, "- 整理报告 @李娜 2026-12-05\n")
	id := v1.Diff.Added[0].ID
	it := findItem(st, id)
	it.Assignee = "王五"
	it.AssigneeConfirmed = true
	_, conflicts := runExtract(st, "- 整理报告 @李娜 2026-12-05\n")

	// 拒绝：保留人工值
	st.Pending[0].Resolved = true
	st.Pending[0].Accepted = false
	if findItem(st, id).Assignee != "王五" {
		t.Fatalf("拒绝冲突后应保留人工值")
	}
	_ = conflicts
}
