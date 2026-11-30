package service

import (
	"errors"
	"testing"

	"resumereview/internal/model"
	"resumereview/internal/store"
)

const v1 = `姓名: 张三
邮箱: zhang@example.com
电话: 13800000000
技能: Go
工作经历: A 公司`

const v2 = `姓名: 张三
邮箱: zhang.new@example.com
电话: 13800000000
技能: Go, K8s
工作经历: B 公司；A 公司`

func newTestService(t *testing.T) (*Service, *model.Candidate) {
	t.Helper()
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := New(st)
	c, err := svc.Create(v1, "v1.txt")
	if err != nil {
		t.Fatal(err)
	}
	return svc, c
}

func TestCreateSeedsPendingFieldsAndInitAudit(t *testing.T) {
	svc, c := newTestService(t)
	if len(c.Versions) != 1 {
		t.Fatalf("版本数 = %d, 期望 1", len(c.Versions))
	}
	for _, key := range model.FieldKeys {
		fs := c.Fields[key]
		if fs.Status != model.StatusPending || fs.Rev != 1 || fs.SourceVersion == "" {
			t.Fatalf("字段 %s 初始状态异常: %+v", key, fs)
		}
	}
	if got := c.Audit[0].Action; got != model.ActionInit {
		t.Fatalf("首条审计 = %q, 期望 init", got)
	}

	// 缺姓名的简历必须被 mock 解析器拒绝。
	if _, err := svc.Create("邮箱: no-name@example.com\n", "x.txt"); err == nil {
		t.Fatal("缺少姓名应解析失败")
	}
}

func TestUploadAlignsChangedFieldsAndKeepsSource(t *testing.T) {
	svc, c := newTestService(t)
	updated, err := svc.UploadVersion(c.ID, v2, "v2.txt")
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Versions) != 2 {
		t.Fatalf("版本数 = %d, 期望 2", len(updated.Versions))
	}
	email := updated.Fields["email"]
	if email.Current != "zhang.new@example.com" || email.SourceVersion != updated.Versions[1].ID {
		t.Fatalf("邮箱未对齐新版: %+v", email)
	}
	if email.Status != model.StatusPending {
		t.Fatalf("变化字段应为 pending, 实际 %s", email.Status)
	}
	phone := updated.Fields["phone"]
	if phone.Rev != 1 || phone.Status != model.StatusPending {
		t.Fatalf("未变化字段不应升版本: %+v", phone)
	}

	// 姓名不同的简历不能挂到同一人名下。
	if _, err := svc.UploadVersion(c.ID, "姓名: 李四\n邮箱: li@example.com\n", "v3.txt"); err == nil {
		t.Fatal("姓名不一致应拒绝上传")
	}
}

func TestDecideAcceptRejectAndOptimisticConflict(t *testing.T) {
	svc, c := newTestService(t)
	updated, err := svc.UploadVersion(c.ID, v2, "v2.txt")
	if err != nil {
		t.Fatal(err)
	}
	rev := updated.Fields["email"].Rev

	// 审核人 A 先采纳，rev 自增。
	afterA, err := svc.Decide(c.ID, DecideRequest{
		Field: "email", Action: model.ActionAccept, Reviewer: "reviewer-a", ExpectedRev: rev,
	})
	if err != nil {
		t.Fatal(err)
	}
	if afterA.Fields["email"].Status != model.StatusAccepted || afterA.Fields["email"].UpdatedBy != "reviewer-a" {
		t.Fatalf("采纳状态异常: %+v", afterA.Fields["email"])
	}

	// 审核人 B 拿着旧 rev 操作同一字段，必须冲突且不得覆盖。
	_, err = svc.Decide(c.ID, DecideRequest{
		Field: "email", Action: model.ActionReject, Reviewer: "reviewer-b", ExpectedRev: rev,
	})
	var de *DecisionError
	if !errors.As(err, &de) {
		t.Fatalf("期望 DecisionError, 实际 %v", err)
	}
	if de.Conflict.CurrentRev != rev+1 || de.Conflict.AttemptedBy != "reviewer-b" {
		t.Fatalf("冲突记录异常: %+v", de.Conflict)
	}
	again, err := svc.store.Get(c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if again.Fields["email"].Status != model.StatusAccepted || again.Fields["email"].UpdatedBy != "reviewer-a" {
		t.Fatal("后写覆盖了先写结果")
	}
	if len(again.Conflicts) != 1 || again.Conflicts[0].Resolved {
		t.Fatalf("应存在一条未解决冲突: %+v", again.Conflicts)
	}

	// B 刷新后用新 rev 重新决策，冲突标记为已解决。
	again, err = svc.Decide(c.ID, DecideRequest{
		Field: "email", Action: model.ActionReject, Reviewer: "reviewer-b",
		ExpectedRev: again.Fields["email"].Rev,
	})
	if err != nil {
		t.Fatal(err)
	}
	if again.Fields["email"].Status != model.StatusRejected {
		t.Fatal("刷新后重新决策应成功")
	}
	if !again.Conflicts[0].Resolved {
		t.Fatal("新决策落地后冲突应自动标记已解决")
	}
}

func TestRollbackRestoresHistoricalValue(t *testing.T) {
	svc, c := newTestService(t)
	updated, err := svc.UploadVersion(c.ID, v2, "v2.txt")
	if err != nil {
		t.Fatal(err)
	}
	var initEvent model.AuditEvent
	for _, ev := range updated.Audit {
		if ev.Field == "email" && ev.Action == model.ActionInit {
			initEvent = ev
		}
	}
	rolled, err := svc.Rollback(c.ID, "email", initEvent.ID, "reviewer-a")
	if err != nil {
		t.Fatal(err)
	}
	fs := rolled.Fields["email"]
	if fs.Current != "zhang@example.com" || fs.SourceVersion != c.Versions[0].ID {
		t.Fatalf("回退未恢复历史值与来源: %+v", fs)
	}
	if fs.Status != model.StatusPending {
		t.Fatalf("回退后状态应为 pending, 实际 %s", fs.Status)
	}
	last := rolled.Audit[len(rolled.Audit)-1]
	if last.Action != model.ActionRollback || last.ToValue != "zhang@example.com" {
		t.Fatalf("回退审计异常: %+v", last)
	}

	if _, err := svc.Rollback(c.ID, "email", "missing-id", "reviewer-a"); err == nil {
		t.Fatal("不存在的审计记录应回退失败")
	}
}
