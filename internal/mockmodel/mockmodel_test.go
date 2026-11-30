package mockmodel

import "testing"

func TestClassifyTopic(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    string
	}{
		{"登录", "登录时一直收不到验证码", "login"},
		{"支付", "自动续费扣费了怎么退款", "payment"},
		{"性能", "新版本启动卡顿还会闪退", "performance"},
		{"界面", "深色模式的界面字体很好看", "ui"},
		{"通知", "半夜推送通知太多很打扰", "notification"},
		{"数据", "换手机后数据同步失败记录丢失", "data"},
		{"客服", "人工客服回复很快", "support"},
		{"其他", "希望加一个离线模式", OtherKey},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ClassifyTopic(tc.content); got != tc.want {
				t.Fatalf("ClassifyTopic(%q) = %q, want %q", tc.content, got, tc.want)
			}
		})
	}
}

func TestAnalyzeSentiment(t *testing.T) {
	cases := []struct {
		content string
		want    string
	}{
		{"界面好看，用起来很流畅，非常满意", SentimentPositive},
		{"闪退加卡顿，体验很差，太失望了", SentimentNegative},
		{"希望后续增加离线模式", SentimentNeutral},
	}
	for _, tc := range cases {
		if got := AnalyzeSentiment(tc.content); got != tc.want {
			t.Errorf("AnalyzeSentiment(%q) = %q, want %q", tc.content, got, tc.want)
		}
	}
}

func TestMockScoreInRange(t *testing.T) {
	for _, content := range []string{"", "登录失败", "支付退款客服同步卡顿闪退通知界面数据"} {
		score := MockScore(content)
		if score < 0 || score >= 1 {
			t.Errorf("MockScore(%q) = %v, 超出 [0,1) 范围", content, score)
		}
	}
}
