package model

import (
	"fmt"
	"strings"
	"testing"

	"kbqa/internal/docparse"
	"kbqa/internal/store"
)

func buildDoc(t *testing.T, id, filename string, version int, content string) *store.Document {
	t.Helper()
	paras := docparse.Parse(filename, content)
	for i := range paras {
		paras[i].ID = paragraphID(id, version, i)
	}
	return &store.Document{
		ID:         id,
		Filename:   filename,
		Version:    version,
		Content:    content,
		Paragraphs: paras,
	}
}

func paragraphID(id string, version, index int) string {
	return fmt.Sprintf("%s_v%d_p%d", id, version, index)
}

const handbook = `# 员工手册

公司年假天数按工龄计算，入职满一年可享受 5 天带薪年假。

## 报销制度

差旅报销需要在出差结束后 10 个工作日内提交发票，逾期不予受理。

## 远程办公

每周可申请两天远程办公，需提前在 OA 系统提交申请并由直属主管审批。
`

func TestAnswerWithCitations(t *testing.T) {
	engine := NewEngine()
	docs := []*store.Document{buildDoc(t, "doc_1", "handbook.md", 1, handbook)}

	answer := engine.Answer("年假有多少天？", nil, docs)
	if answer.Insufficient {
		t.Fatalf("expected a grounded answer, got insufficient: %q", answer.Text)
	}
	if len(answer.Citations) == 0 {
		t.Fatal("expected citations, got none")
	}
	leave := findCitation(answer.Citations, "年假")
	if leave == nil {
		t.Fatalf("expected a citation containing 年假: %+v", answer.Citations)
	}
	if leave.Filename != "handbook.md" || leave.Version != 1 {
		t.Fatalf("unexpected citation identity: %+v", leave)
	}
	if leave.CharStart < 0 || leave.CharEnd <= leave.CharStart {
		t.Fatalf("citation must carry source offsets: %+v", leave)
	}
}

func findCitation(citations []store.Citation, keyword string) *store.Citation {
	for i := range citations {
		if strings.Contains(citations[i].Snippet, keyword) {
			return &citations[i]
		}
	}
	return nil
}

func TestVagueFollowupRewritesToLastQuestion(t *testing.T) {
	engine := NewEngine()
	docs := []*store.Document{buildDoc(t, "doc_1", "handbook.md", 1, handbook)}
	history := []store.Message{{Role: "user", Text: "年假有多少天？"}}

	rewritten := engine.Rewrite("然后呢？", history)
	if !strings.Contains(rewritten, "年假") {
		t.Fatalf("follow-up should inherit the previous topic, got %q", rewritten)
	}
	answer := engine.Answer("然后呢？", history, docs)
	if answer.Insufficient || len(answer.Citations) == 0 {
		t.Fatalf("follow-up should stay grounded: %+v", answer)
	}
	answerPunct := engine.Answer("然后呢？？！", history, docs)
	if answerPunct.Insufficient {
		t.Fatalf("punctuated follow-up should still inherit context: %q", answerPunct.Text)
	}
}

func TestInsufficientInformation(t *testing.T) {
	engine := NewEngine()
	docs := []*store.Document{buildDoc(t, "doc_1", "handbook.md", 1, handbook)}

	answer := engine.Answer("公司食堂的午餐价格是多少？", nil, docs)
	if !answer.Insufficient {
		t.Fatalf("expected insufficient notice, got: %+v", answer)
	}
	if len(answer.Citations) != 0 {
		t.Fatalf("insufficient answer must not cite anything, got %d", len(answer.Citations))
	}
}

func TestCitationsExpireAfterDocumentUpdate(t *testing.T) {
	engine := NewEngine()
	oldDoc := buildDoc(t, "doc_1", "handbook.md", 1, handbook)
	answer := engine.Answer("报销发票什么时候提交？", nil, []*store.Document{oldDoc})
	if len(answer.Citations) == 0 {
		t.Fatal("expected citations before update")
	}

	updated := buildDoc(t, "doc_1", "handbook.md", 2,
		"# 员工手册\n\n差旅报销需要在出差结束后 5 个工作日内提交发票。\n")
	matches := engine.Search([]*store.Document{updated}, "报销发票什么时候提交？")
	if len(matches) == 0 || matches[0].Doc.Version != 2 {
		t.Fatalf("updated document should be retrievable at version 2: %+v", matches)
	}
	if answer.Citations[0].Version == updated.Version {
		t.Fatal("stored citation must keep the old version so the store can flag it stale")
	}
}
