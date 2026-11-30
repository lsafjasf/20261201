package main

import (
	"strings"
	"testing"
)

func testDataset(t *testing.T) *Dataset {
	t.Helper()
	csvText := `城市,类别,销售额,客户年龄
北京,电子,1200,34
上海,电子,800,28
北京,服装,300,45
广州,电子,1500,31
`
	ds, err := ParseDataset("ds-test", "test", strings.NewReader(csvText))
	if err != nil {
		t.Fatalf("ParseDataset: %v", err)
	}
	return ds
}

func TestAnalyzeGroupSumWithFilter(t *testing.T) {
	ds := testDataset(t)
	resp := MockModel{}.Analyze("每个城市的销售额总和，只要客户年龄大于30的", ds)
	p := resp.Plan
	if len(p.GroupBy) != 1 || p.GroupBy[0] != "城市" {
		t.Fatalf("groupBy = %v", p.GroupBy)
	}
	if len(p.Aggregations) != 1 || p.Aggregations[0].Func != "sum" || p.Aggregations[0].Column != "销售额" {
		t.Fatalf("aggs = %+v", p.Aggregations)
	}
	if len(p.Filters) != 1 || p.Filters[0].Column != "客户年龄" || p.Filters[0].Op != ">" || p.Filters[0].Value != "30" {
		t.Fatalf("filters = %+v", p.Filters)
	}
	for _, m := range resp.Mappings {
		if !m.Found {
			t.Fatalf("unexpected unmapped term %q", m.Term)
		}
	}
}

func TestAnalyzeUnmappedTermWarns(t *testing.T) {
	ds := testDataset(t)
	resp := MockModel{}.Analyze("每个城市的利润总和", ds)
	if len(resp.Warnings) == 0 {
		t.Fatal("expected a warning for unmapped term 利润")
	}
	found := false
	for _, m := range resp.Mappings {
		if m.Term == "利润" && !m.Found {
			found = true
		}
	}
	if !found {
		t.Fatalf("mappings = %+v", resp.Mappings)
	}
}

func TestExecuteGroupedSum(t *testing.T) {
	ds := testDataset(t)
	plan := &QueryPlan{
		Filters:      []Filter{{Column: "客户年龄", Op: ">", Value: "30"}},
		GroupBy:      []string{"城市"},
		Aggregations: []Aggregation{{Func: "sum", Column: "销售额", Alias: "销售额总和"}},
	}
	tab, err := Execute(ds, plan)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	got := map[string]string{}
	for _, row := range tab.Rows {
		got[row[0]] = row[1]
	}
	if got["北京"] != "1500" || got["广州"] != "1500" {
		t.Fatalf("rows = %v", tab.Rows)
	}
	if _, ok := got["上海"]; ok {
		t.Fatalf("上海 should be filtered out: %v", tab.Rows)
	}
}

func TestExecuteStopsOnMissingColumn(t *testing.T) {
	ds := testDataset(t)
	plan := &QueryPlan{
		Filters:      []Filter{{Column: "利润", Op: ">", Value: "10"}},
		Aggregations: []Aggregation{{Func: "count", Alias: "数量"}},
	}
	_, err := Execute(ds, plan)
	if err == nil || !strings.Contains(err.Error(), "列不存在") {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(err.Error(), "利润") || !strings.Contains(err.Error(), "销售额") {
		t.Fatalf("error should name the missing and available columns: %v", err)
	}
}

func TestValueSpotting(t *testing.T) {
	ds := testDataset(t)
	resp := MockModel{}.Analyze("服装类有多少条记录", ds)
	p := resp.Plan
	if len(p.Filters) != 1 || p.Filters[0].Column != "类别" || p.Filters[0].Value != "服装" {
		t.Fatalf("filters = %+v", p.Filters)
	}
	if len(p.Aggregations) != 1 || p.Aggregations[0].Func != "count" {
		t.Fatalf("aggs = %+v", p.Aggregations)
	}
}
