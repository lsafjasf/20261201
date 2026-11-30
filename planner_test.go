package main

import (
	"strings"
	"testing"
)

func demoSnapshot(t *testing.T) Snapshot {
	t.Helper()
	snapshot, err := ParseCSV(strings.NewReader(demoCSV))
	if err != nil {
		t.Fatalf("ParseCSV() error = %v", err)
	}
	return snapshot
}

func TestPlannerBuildsGroupSharePlanAndPreview(t *testing.T) {
	planner := MockPlanner{}
	result := planner.Plan(
		demoSnapshot(t),
		"按部门汇总销售额并增加占比列",
		nil,
	)

	if result.Status != "ready" {
		t.Fatalf("status = %q, errors = %+v", result.Status, result.Errors)
	}
	if result.Plan == nil {
		t.Fatal("expected a plan")
	}
	if result.Plan.GroupBy != "部门" || result.Plan.ValueColumn != "销售额" {
		t.Fatalf("unexpected plan: %+v", result.Plan)
	}
	if !result.Plan.AddShare || result.Plan.ShareColumn != "占比" {
		t.Fatalf("share column was not planned: %+v", result.Plan)
	}
	if len(result.Plan.Steps) != 3 {
		t.Fatalf("steps = %d, want 3", len(result.Plan.Steps))
	}
	if result.Preview == nil || result.TotalRows != 3 {
		t.Fatalf("preview = %+v, totalRows = %d", result.Preview, result.TotalRows)
	}
	if got := result.Preview.Rows[0]; len(got) != 3 ||
		got[0] != "华东" || got[1] != "25700.5" || got[2] != "37.03%" {
		t.Fatalf("first preview row = %#v", got)
	}
}

func TestPlannerAsksForMissingFields(t *testing.T) {
	planner := MockPlanner{}
	snapshot := demoSnapshot(t)

	missingValue := planner.Plan(snapshot, "按部门汇总并增加占比列", nil)
	if missingValue.Status != "needs_input" || len(missingValue.Questions) != 1 {
		t.Fatalf("missing value result = %+v", missingValue)
	}
	if missingValue.Questions[0].Key != "value_column" {
		t.Fatalf("question key = %q", missingValue.Questions[0].Key)
	}
	if missingValue.Preview != nil {
		t.Fatal("ambiguous plan must not include a preview")
	}

	missingGroup := planner.Plan(snapshot, "汇总销售额并增加占比列", nil)
	if missingGroup.Status != "needs_input" || len(missingGroup.Questions) != 1 {
		t.Fatalf("missing group result = %+v", missingGroup)
	}
	if missingGroup.Questions[0].Key != "group_by" {
		t.Fatalf("question key = %q", missingGroup.Questions[0].Key)
	}
}

func TestPlannerUsesSupplementalAnswer(t *testing.T) {
	planner := MockPlanner{}
	result := planner.Plan(
		demoSnapshot(t),
		"按部门汇总并增加占比列",
		map[string]string{"value_column": "销售额"},
	)
	if result.Status != "ready" {
		t.Fatalf("status = %q, errors = %+v", result.Status, result.Errors)
	}
	if result.Plan.ValueColumn != "销售额" {
		t.Fatalf("value column = %q", result.Plan.ValueColumn)
	}
}

func TestPlannerStopsPreviewForUnknownColumns(t *testing.T) {
	planner := MockPlanner{}
	snapshot := demoSnapshot(t)
	cases := []struct {
		prompt string
		field  string
	}{
		{prompt: "按区域汇总销售额", field: "group_by"},
		{prompt: "按部门汇总利润", field: "value_column"},
	}
	for _, testCase := range cases {
		t.Run(testCase.field, func(t *testing.T) {
			result := planner.Plan(snapshot, testCase.prompt, nil)
			if result.Status != "invalid" {
				t.Fatalf("status = %q, want invalid", result.Status)
			}
			if result.Preview != nil {
				t.Fatal("invalid plan must not include a preview")
			}
			if len(result.Errors) != 1 ||
				result.Errors[0].Code != "column_not_found" ||
				result.Errors[0].Field != testCase.field {
				t.Fatalf("errors = %+v", result.Errors)
			}
		})
	}
}

func TestPlannerRecognizesAmbiguousGrouping(t *testing.T) {
	planner := MockPlanner{}
	result := planner.Plan(
		demoSnapshot(t),
		"按部门和员工汇总销售额",
		nil,
	)
	if result.Status != "needs_input" || result.Preview != nil {
		t.Fatalf("result = %+v", result)
	}
	if len(result.Questions) != 1 || len(result.Questions[0].Options) != 2 {
		t.Fatalf("questions = %+v", result.Questions)
	}
}
