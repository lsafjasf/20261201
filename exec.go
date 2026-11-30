package main

import (
	"strconv"
	"strings"
)

func matchAll(ds *Dataset, row Row, filters []Filter) bool {
	for _, f := range filters {
		if !matchFilter(ds, row, f) {
			return false
		}
	}
	return true
}

func matchFilter(ds *Dataset, row Row, f Filter) bool {
	idx := ds.colIndex(f.Column)
	if idx < 0 {
		return false
	}
	cell := strings.TrimSpace(row[idx])
	want := strings.TrimSpace(f.Value)

	switch f.Op {
	case "contains":
		return strings.Contains(cell, want)
	case "=", "==":
		return cell == want
	case "!=":
		return cell != want
	}

	// Numeric comparisons; fall back to string compare if not numeric.
	cn, cerr := strconv.ParseFloat(cell, 64)
	wn, werr := strconv.ParseFloat(want, 64)
	var cmp int
	if cerr == nil && werr == nil {
		switch {
		case cn < wn:
			cmp = -1
		case cn > wn:
			cmp = 1
		}
	} else {
		cmp = strings.Compare(cell, want)
	}
	switch f.Op {
	case ">":
		return cmp > 0
	case ">=":
		return cmp >= 0
	case "<":
		return cmp < 0
	case "<=":
		return cmp <= 0
	}
	return false
}

func aggregate(ds *Dataset, rows []Row, aggs []Aggregation) []string {
	out := make([]string, len(aggs))
	for i, a := range aggs {
		out[i] = aggregateOne(ds, rows, a)
	}
	return out
}

func aggregateOne(ds *Dataset, rows []Row, a Aggregation) string {
	if a.Func == "count" {
		return strconv.Itoa(len(rows))
	}
	idx := ds.colIndex(a.Column)
	var vals []float64
	for _, row := range rows {
		if n, err := strconv.ParseFloat(strings.TrimSpace(row[idx]), 64); err == nil {
			vals = append(vals, n)
		}
	}
	if len(vals) == 0 {
		return ""
	}
	switch a.Func {
	case "sum":
		sum := 0.0
		for _, v := range vals {
			sum += v
		}
		return formatNum(sum)
	case "avg":
		sum := 0.0
		for _, v := range vals {
			sum += v
		}
		return formatNum(sum / float64(len(vals)))
	case "min":
		m := vals[0]
		for _, v := range vals[1:] {
			if v < m {
				m = v
			}
		}
		return formatNum(m)
	case "max":
		m := vals[0]
		for _, v := range vals[1:] {
			if v > m {
				m = v
			}
		}
		return formatNum(m)
	}
	return ""
}

func formatNum(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}
