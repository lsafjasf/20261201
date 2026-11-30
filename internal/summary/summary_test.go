package summary

import (
	"testing"

	"summaryapp/internal/model"
)

const fixtureBody = `摘要系统需要在用户切换摘要长度时重新选择句子。[1]
短摘要只保留核心结论，标准摘要覆盖背景与结果，要点列表拆分独立事实。[2]
事实核查会比对摘要与正文的词条和数字，发现冲突时给出提示。[3]
引用覆盖统计正文中的引用标记有多少进入了当前摘要。[4]
正文更新后，未锁定的摘要会自动重算，锁定版本保持不变并标记为过期。[5]
多个长度版本可以并排比较，差异以新增和删除片段高亮展示。[6]
前端在视图切换时保留每个版本未保存的编辑内容，避免丢失编辑状态。[7]`

// 从正文摘录生成的摘要应当通过事实核查，且引用标记不被当作声明。
func TestGeneratedSummariesAreSupported(t *testing.T) {
	for _, length := range model.AllLens() {
		content := Generate(fixtureBody, length)
		if content == "" {
			t.Fatalf("%s 摘要为空", length)
		}
		fact := CheckFact(fixtureBody, content)
		if fact.Status != model.FactOK {
			t.Fatalf("%s 事实核查 = %s (%.2f)，期望 supported", length, fact.Status, fact.Score)
		}
		if fact.ClaimCount == 0 {
			t.Fatalf("%s 声明数为 0", length)
		}
	}
}

// 正文中不存在的数字必须判定为事实冲突。
func TestConflictNumberDetected(t *testing.T) {
	fact := CheckFact(fixtureBody, "系统在 999 篇样本上达到目标。[1]")
	if fact.Status != model.FactConflict {
		t.Fatalf("状态 = %s，期望 conflict", fact.Status)
	}
	if len(fact.Issues) == 0 {
		t.Fatal("冲突时应给出 issue")
	}
}

// 引用覆盖应统计正文中被摘要引用的标记，并列出缺失编号。
func TestCitationCoverage(t *testing.T) {
	coverage := CheckCoverage(fixtureBody, "摘要系统需要在用户切换摘要长度时重新选择句子。[1] [3]")
	if coverage.CitationsAll != 7 || coverage.Covered != 2 || coverage.Missing != 5 {
		t.Fatalf("覆盖统计异常: %+v", coverage)
	}
	if coverage.Ratio < 0.28 || coverage.Ratio > 0.29 {
		t.Fatalf("比率异常: %f", coverage.Ratio)
	}
}

// LCS 差异必须识别新增与删除片段。
func TestDiffDetectsChange(t *testing.T) {
	diff := Diff("旧的摘要内容", "新的摘要内容哦")
	if !diff.Changed || diff.Added != 2 || diff.Removed != 1 {
		t.Fatalf("差异统计异常: %+v", diff)
	}
}

// 长度不同，输出内容与形式应有区别（要点列表带 "- " 前缀）。
func TestLengthsDiffer(t *testing.T) {
	bullets := Generate(fixtureBody, model.LenBullets)
	short := Generate(fixtureBody, model.LenShort)
	if bullets == short {
		t.Fatal("要点列表与短摘要不应相同")
	}
	if !contains(bullets, "\n- ") {
		t.Fatalf("要点列表缺少项目符号: %q", bullets)
	}
}

func contains(text, sub string) bool {
	return len(text) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(text); i++ {
			if text[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}
