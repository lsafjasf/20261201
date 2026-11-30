package main

import (
	"strings"
	"testing"
	"time"
)

func TestParseCSVImports(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)
	content := "客户,渠道,投诉内容,时间\n" +
		"张女士,电话,收到的杯子边缘破损,\"2026-11-28 10:20\"\n" +
		"李先生,在线客服,退款申请一周仍未处理,2026-11-29\n"
	records, err := parseImports(content, "auto", now)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatalf("expected 2 records, got %d", len(records))
	}
	if records[0].Customer != "张女士" || records[0].Channel != "电话" {
		t.Fatalf("unexpected first record: %#v", records[0])
	}
	if records[0].OccurredAt.Format("2006-01-02 15:04") != "2026-11-28 10:20" {
		t.Fatalf("unexpected date: %s", records[0].OccurredAt)
	}
}

func TestParseJSONAndPlainText(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)
	jsonContent := `{"complaints":[{"客户":"王先生","渠道":"小程序","投诉内容":"商品有明显划痕","时间":"2026-11-30"}]}`
	records, err := parseImports(jsonContent, "json", now)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Content != "商品有明显划痕" {
		t.Fatalf("unexpected JSON records: %#v", records)
	}

	plain := "- 退款一直没有到账\n- 门店排队超过一小时\n"
	records, err = parseImports(plain, "txt", now)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 || strings.Contains(records[0].Content, "-") {
		t.Fatalf("unexpected plain records: %#v", records)
	}
}

func TestAnalyzeComplaintCategories(t *testing.T) {
	cases := []struct {
		content  string
		category string
	}{
		{"收到的陶瓷杯边缘破损，外包装也被压坏了。", categoryProduct},
		{"退款申请提交一周仍未审核，客服也查不到进度。", categoryProcess},
		{"门店停车位太少，休息区环境也很拥挤。", categoryEnvironment},
	}
	for _, test := range cases {
		t.Run(test.category, func(t *testing.T) {
			analysis := analyzeComplaint(test.content)
			if analysis.Category != test.category {
				t.Fatalf("expected %s, got %s (%s)", test.category, analysis.Category, analysis.Cluster.Name)
			}
		})
	}
}
