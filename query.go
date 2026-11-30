package main

import (
	"fmt"
	"strings"
)

// QueryPlan is the confirmed, executable form of a user question.
type QueryPlan struct {
	Filters      []Filter      `json:"filters"`
	GroupBy      []string      `json:"groupBy"`
	Aggregations []Aggregation `json:"aggregations"`
	OrderBy      string        `json:"orderBy,omitempty"`
	OrderDesc    bool          `json:"orderDesc,omitempty"`
	Limit        int           `json:"limit,omitempty"`
}

type Filter struct {
	Column string `json:"column"`
	Op     string `json:"op"` // = != > >= < <= contains
	Value  string `json:"value"`
}

type Aggregation struct {
	Func   string `json:"func"` // count sum avg min max
	Column string `json:"column,omitempty"`
	Alias  string `json:"alias"`
}

// FieldMapping links a term in the question to a real CSV column.
type FieldMapping struct {
	Term   string `json:"term"`
	Column string `json:"column"`
	Found  bool   `json:"found"`
}

// ValidateColumns stops execution when any referenced column is missing.
func ValidateColumns(ds *Dataset, p *QueryPlan) error {
	check := func(col, where string) error {
		if col == "" {
			return nil
		}
		if ds.colIndex(col) < 0 {
			return fmt.Errorf("列不存在: %q（出现于%s）。可用列: %s",
				col, where, strings.Join(ds.ColumnNames(), ", "))
		}
		return nil
	}
	for i, f := range p.Filters {
		if err := check(f.Column, fmt.Sprintf("筛选条件 #%d", i+1)); err != nil {
			return err
		}
	}
	for _, g := range p.GroupBy {
		if err := check(g, "分组字段"); err != nil {
			return err
		}
	}
	for _, a := range p.Aggregations {
		if a.Func != "count" {
			if err := check(a.Column, "聚合字段"); err != nil {
				return err
			}
			typ, _ := ds.ColumnType(a.Column)
			if typ != "number" {
				return fmt.Errorf("列 %q 不是数值列，无法做 %s 聚合", a.Column, a.Func)
			}
		}
	}
	if p.OrderBy != "" {
		if err := check(p.OrderBy, "排序字段"); err != nil {
			// OrderBy may reference an aggregation alias; allow that.
			ok := false
			for _, a := range p.Aggregations {
				if a.Alias == p.OrderBy {
					ok = true
				}
			}
			if !ok {
				return err
			}
		}
	}
	return nil
}

// ResultTable is the executed output.
type ResultTable struct {
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
	Total   int        `json:"total"`
}

func Execute(ds *Dataset, p *QueryPlan) (*ResultTable, error) {
	if err := ValidateColumns(ds, p); err != nil {
		return nil, err
	}

	filtered := make([]Row, 0, len(ds.Rows))
	for _, row := range ds.Rows {
		if matchAll(ds, row, p.Filters) {
			filtered = append(filtered, row)
		}
	}

	if len(p.GroupBy) == 0 {
		return executeFlat(ds, filtered, p)
	}
	return executeGrouped(ds, filtered, p)
}
