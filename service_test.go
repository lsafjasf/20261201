package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 固定时钟：2026-06-01 06:00 UTC
// 上海 14:00（工作时段）、柏林 08:00（工作时段）、纽约 02:00（非工作时段）
func fixedNow() time.Time {
	return time.Date(2026, 6, 1, 6, 0, 0, 0, time.UTC)
}

func newTestService(t *testing.T) *Service {
	t.Helper()
	store, err := openStoreAt(filepath.Join(t.TempDir(), "data.json"), fixedNow())
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(store, MockModel{}, &MockMailer{Sent: []SentMail{}})
	svc.now = fixedNow
	return svc
}

func followUpByQuote(t *testing.T, svc *Service, quoteID string) *FollowUp {
	t.Helper()
	var out *FollowUp
	svc.store.View(func(d *Data) {
		for i := range d.FollowUps {
			if d.FollowUps[i].QuoteID == quoteID {
				cp := d.FollowUps[i]
				out = &cp
			}
		}
	})
	if out == nil {
		t.Fatalf("报价 %s 没有跟进记录", quoteID)
	}
	return out
}

func TestGenerateRemindersIdempotent(t *testing.T) {
	svc := newTestService(t)
	n, err := svc.GenerateReminders(fixedNow())
	if err != nil {
		t.Fatal(err)
	}
	if n != 4 {
		t.Fatalf("首次应生成 4 条，实际 %d", n)
	}
	n, _ = svc.GenerateReminders(fixedNow())
	if n != 0 {
		t.Fatalf("重复扫描应生成 0 条，实际 %d", n)
	}
}

func TestSendSuccessAndNoDuplicate(t *testing.T) {
	svc := newTestService(t)
	svc.GenerateReminders(fixedNow())
	fu := followUpByQuote(t, svc, "q1")

	got, err := svc.Send(fu.ID, SourceManual)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusSent || got.Source != SourceManual {
		t.Fatalf("期望 sent/manual，实际 %s/%s", got.Status, got.Source)
	}
	if len(svc.mailer.Sent) != 1 {
		t.Fatalf("mock 网关应发出 1 封，实际 %d", len(svc.mailer.Sent))
	}

	// 重复点击：不创建第二封邮件
	if _, err := svc.Send(fu.ID, SourceManual); err != ErrAlreadySent {
		t.Fatalf("重复发送应返回 ErrAlreadySent，实际 %v", err)
	}
	if len(svc.mailer.Sent) != 1 {
		t.Fatalf("重复点击后仍应只有 1 封，实际 %d", len(svc.mailer.Sent))
	}
}

func TestSendNoContactKeepsBody(t *testing.T) {
	svc := newTestService(t)
	svc.GenerateReminders(fixedNow())
	fu := followUpByQuote(t, svc, "q3") // 无联系人客户

	got, err := svc.Send(fu.ID, SourceManual)
	if err == nil || !strings.Contains(err.Error(), "联系人") {
		t.Fatalf("应报联系人缺失，实际 %v", err)
	}
	if got.Status != StatusFailed || got.Body == "" {
		t.Fatalf("应失败且保留原文，status=%s body=%q", got.Status, got.Body)
	}
}

func TestTimezoneBlock(t *testing.T) {
	svc := newTestService(t)
	svc.GenerateReminders(fixedNow())
	fu := followUpByQuote(t, svc, "q4") // 纽约客户，当地 02:00

	got, err := svc.Send(fu.ID, SourceManual)
	if err == nil || !strings.Contains(err.Error(), "工作时段") {
		t.Fatalf("应被时区检查拦截，实际 %v", err)
	}
	if got.Status != StatusFailed {
		t.Fatalf("状态应为 failed，实际 %s", got.Status)
	}
}

func TestFailureKeepsBodyAndRetryRecordsSource(t *testing.T) {
	svc := newTestService(t)
	svc.GenerateReminders(fixedNow())
	fu := followUpByQuote(t, svc, "q1")

	// 第一次发送：mock 网关故障
	svc.mailer.ForceFail = map[string]bool{"wanglei@yunqi.example": true}
	got, err := svc.Send(fu.ID, SourceAuto)
	if err == nil {
		t.Fatal("应发送失败")
	}
	if got.Status != StatusFailed || got.Body != fu.Body || got.Subject != fu.Subject {
		t.Fatalf("失败后应保留原文，status=%s", got.Status)
	}

	// 故障恢复后人工重试
	svc.mailer.ForceFail = nil
	got, err = svc.Send(fu.ID, SourceManual)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusSent || got.Source != SourceManual {
		t.Fatalf("重试后应 sent 且来源为 manual，实际 %s/%s", got.Status, got.Source)
	}
	if got.Body != fu.Body {
		t.Fatal("重试发送的应是原始草稿内容")
	}
	if len(svc.mailer.Sent) != 1 {
		t.Fatalf("最终应只发出 1 封，实际 %d", len(svc.mailer.Sent))
	}
}
