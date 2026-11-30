package main

import "testing"

const testSource = `专注力并不是一种固定不变的天赋。它会被环境、工具和日常习惯持续塑造。

频繁查看消息会让大脑不断切换任务上下文。每一次切换都产生额外成本，让人更难进入深度状态。

即时反馈也会改变我们的期待。短视频和社交信息流提供不确定的奖励，使延迟满足变得更加困难。

重建专注需要重新设计环境。关闭非必要通知，为重要任务保留完整时间块，并在深度工作后真正休息。

当我们为注意力建立边界，专注就会从偶然状态变成可以重复的工作方式。`

func TestGenerateMockDraftProducesThreeLevels(t *testing.T) {
	draft := generateMockDraft(testSource, "专注力可以被训练")
	if draft.Title != "专注力可以被训练" {
		t.Fatalf("unexpected title: %q", draft.Title)
	}
	if err := validateDraft(draft.Title, draft.Outline); err != nil {
		t.Fatalf("generated draft is invalid: %v", err)
	}
	if got := countNodes(draft.Outline); got < 9 {
		t.Fatalf("expected a substantive outline, got %d nodes", got)
	}
	for _, section := range draft.Outline {
		if section.CorePoint == "" || len(section.Children) == 0 {
			t.Fatal("section must have a core point and children")
		}
		for _, child := range section.Children {
			if child.CorePoint == "" || len(child.Children) == 0 {
				t.Fatal("second-level node must have a core point and children")
			}
			for _, leaf := range child.Children {
				if leaf.CorePoint == "" {
					t.Fatal("third-level node must have a core point")
				}
				if len(leaf.Children) != 0 {
					t.Fatal("mock outline must not exceed three levels")
				}
			}
		}
	}
}

func TestGenerateMockDraftHandlesSingleParagraph(t *testing.T) {
	source := "这是一个单段测试。它没有换行，但仍然应该生成结构。第二句话提供观点。第三句话补充例子。第四句话说明原因。第五句话给出行动。第六句话完成收束。"
	draft := generateMockDraft(source, "")
	if err := validateDraft(draft.Title, draft.Outline); err != nil {
		t.Fatalf("single paragraph draft is invalid: %v", err)
	}
	if draft.Title == "" {
		t.Fatal("title should be inferred from source")
	}
}
