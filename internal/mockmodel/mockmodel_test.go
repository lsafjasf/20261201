package mockmodel

import (
	"strings"
	"testing"

	"callnotes/internal/domain"
)

func TestParseAndExtractPreservesEvidence(t *testing.T) {
	t.Parallel()
	text := `[00:05] 销售：周总您好，想再确认一下对账需求。
[00:12] 客户：我们现在 32 家门店都用表格对账，希望能自动汇总并按区域导出。
[00:24] 客户：不过我们比较担心和现有 ERP 的对接。
[00:35] 客户：今年信息化预算大概 15 万元，采购还要走三家比价。
[00:46] 客户：最好 12 月 12 日之前给我们报价单。
[00:58] 销售：我明天发出试用账号，下周三前安排一次技术演示。`
	segments, err := ParseTranscript("demo.txt", text)
	if err != nil {
		t.Fatal(err)
	}
	if len(segments) != 6 {
		t.Fatalf("expected 6 segments, got %d", len(segments))
	}

	fields := Extract(segments, 2)
	if len(fields) != len(domain.FieldOrder) {
		t.Fatalf("expected 5 fields, got %d", len(fields))
	}
	for _, field := range fields {
		if field.Value == "" {
			t.Errorf("field %s was not extracted", field.Key)
		}
		if field.Evidence == nil {
			t.Errorf("field %s has no evidence", field.Key)
			continue
		}
		if field.Evidence.Version != 2 {
			t.Errorf("field %s evidence version = %d", field.Key, field.Evidence.Version)
		}
		if field.Evidence.SegmentID == "" {
			t.Errorf("field %s evidence has no segment id", field.Key)
		}
		segmentFound := false
		for _, segment := range segments {
			if segment.ID == field.Evidence.SegmentID && strings.Contains(segment.Text, field.Evidence.Quote) {
				segmentFound = true
				break
			}
		}
		if !segmentFound {
			t.Errorf("field %s evidence does not match its source segment", field.Key)
		}
	}

	budget := fieldByKey(fields, domain.FieldBudget)
	if !strings.Contains(budget.Value, "15 万元") {
		t.Fatalf("budget extraction missed the amount: %q", budget.Value)
	}
}

func TestParseJSONSegments(t *testing.T) {
	t.Parallel()
	text := `[{"id":"a","speaker":"客户","startMs":1000,"endMs":4000,"text":"我们需要自动对账。"}]`
	segments, err := ParseTranscript("demo.json", text)
	if err != nil {
		t.Fatal(err)
	}
	if len(segments) != 1 || segments[0].ID != "a" || segments[0].StartMs != 1000 {
		t.Fatalf("unexpected segments: %#v", segments)
	}
}

func fieldByKey(fields []domain.Field, key domain.FieldKey) domain.Field {
	for _, field := range fields {
		if field.Key == key {
			return field
		}
	}
	return domain.Field{}
}
