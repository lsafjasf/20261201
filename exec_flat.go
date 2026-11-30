package main

import (
	"sort"
	"strconv"
)

// executeFlat handles plans without grouping: either a single aggregate
// summary row, or a plain row listing when no aggregation is requested.
func executeFlat(ds *Dataset, rows []Row, p *QueryPlan) (*ResultTable, error) {
	if len(p.Aggregations) > 0 {
		t := &ResultTable{Total: len(rows)}
		for _, a := range p.Aggregations {
			t.Columns = append(t.Columns, a.Alias)
		}
		t.Rows = append(t.Rows, aggregate(ds, rows, p.Aggregations))
		return t, nil
	}
	t := &ResultTable{Columns: ds.ColumnNames(), Total: len(rows)}
	out := append([]Row(nil), rows...)
	sortRows(ds, out, p.OrderBy, p.OrderDesc)
	limit := p.Limit
	if limit <= 0 || limit > len(out) {
		limit = len(out)
	}
	for _, r := range out[:limit] {
		t.Rows = append(t.Rows, append([]string(nil), r...))
	}
	return t, nil
}

// executeGrouped buckets rows by GroupBy values and aggregates each bucket.
func executeGrouped(ds *Dataset, rows []Row, p *QueryPlan) (*ResultTable, error) {
	type bucket struct {
		key  []string
		rows []Row
	}
	var order []*bucket
	index := map[string]*bucket{}
	gidx := make([]int, len(p.GroupBy))
	for i, g := range p.GroupBy {
		gidx[i] = ds.colIndex(g)
	}
	for _, row := range rows {
		key := make([]string, len(gidx))
		for i, gi := range gidx {
			key[i] = row[gi]
		}
		ks := joinKey(key)
		b, ok := index[ks]
		if !ok {
			b = &bucket{key: key}
			index[ks] = b
			order = append(order, b)
		}
		b.rows = append(b.rows, row)
	}
	t := &ResultTable{Total: len(order)}
	t.Columns = append(t.Columns, p.GroupBy...)
	aggs := p.Aggregations
	if len(aggs) == 0 {
		aggs = []Aggregation{{Func: "count", Alias: "count"}}
	}
	for _, a := range aggs {
		t.Columns = append(t.Columns, a.Alias)
	}
	for _, b := range order {
		line := append(append([]string(nil), b.key...), aggregate(ds, b.rows, aggs)...)
		t.Rows = append(t.Rows, line)
	}
	sortTable(t, p.OrderBy, p.OrderDesc)
	if p.Limit > 0 && p.Limit < len(t.Rows) {
		t.Rows = t.Rows[:p.Limit]
	}
	return t, nil
}

func sortRows(ds *Dataset, rows []Row, orderBy string, desc bool) {
	if orderBy == "" {
		return
	}
	idx := ds.colIndex(orderBy)
	if idx < 0 {
		return
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return lessCell(rows[i][idx], rows[j][idx], desc)
	})
}

func sortTable(t *ResultTable, orderBy string, desc bool) {
	if orderBy == "" {
		return
	}
	col := -1
	for i, c := range t.Columns {
		if c == orderBy {
			col = i
		}
	}
	if col < 0 {
		return
	}
	sort.SliceStable(t.Rows, func(i, j int) bool {
		return lessCell(t.Rows[i][col], t.Rows[j][col], desc)
	})
}

func lessCell(a, b string, desc bool) bool {
	an, aerr := strconv.ParseFloat(a, 64)
	bn, berr := strconv.ParseFloat(b, 64)
	if aerr == nil && berr == nil {
		if desc {
			return an > bn
		}
		return an < bn
	}
	if desc {
		return a > b
	}
	return a < b
}

func joinKey(parts []string) string {
	k := ""
	for _, p := range parts {
		k += "\x00" + p
	}
	return k
}
