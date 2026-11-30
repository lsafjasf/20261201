package model

import (
	"testing"

	"leadscore/internal/domain"
)

func TestNormalizeCompany(t *testing.T) {
	cases := map[string]string{
		"Acme Technology Inc.":  "acme",
		"acme technologies ltd": "acme",
		"  ACME, Inc.  ":        "acme",
		"恒信金融集团":                "恒信金融集团",
	}
	for in, want := range cases {
		if got := NormalizeCompany(in); got != want {
			t.Errorf("NormalizeCompany(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizePhoneAndEmail(t *testing.T) {
	if NormalizePhone("+86 138-0013-8000") != NormalizePhone("13800138000") {
		t.Error("同号码不同格式应归一化为相同值")
	}
	if NormalizeEmail(" Foo@Bar.COM ") != "foo@bar.com" {
		t.Error("邮箱归一化应去空格并转小写")
	}
	if NormalizePhone("12345") != "12345" {
		t.Error("短号码应原样保留数字")
	}
}

func TestScoreRangeAndClamp(t *testing.T) {
	score, factors := Score(domain.Attributes{
		Industry: "科技/软件", CompanySize: 5000, WebsiteVisits: 100,
		EmailOpens: 100, DemoRequested: true, WhitepaperDownload: true,
		LastActivityDays: 0, ContactTitle: "高管(CEO/VP)",
	})
	if score > 100 {
		t.Errorf("得分应被截断在 100 以内，got %d", score)
	}
	if len(factors) != 8 {
		t.Errorf("应输出 8 个评分因子，got %d", len(factors))
	}
	cold, _ := Score(domain.Attributes{})
	if cold < 0 || cold > 100 {
		t.Errorf("空属性得分应在 0-100 内，got %d", cold)
	}
}
