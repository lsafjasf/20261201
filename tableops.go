package main

import (
	"errors"
	"fmt"
	"math"
)

const previewLimit = 8

var errInvalidNumber = errors.New("包含非数字内容")

func AggregateSumShare(snapshot Snapshot, groupColumn, valueColumn, shareColumn string) (Snapshot, error) {
	groupIndex := columnIndex(snapshot.Columns, groupColumn)
	if groupIndex < 0 {
		return Snapshot{}, fmt.Errorf("分组列不存在: %s", groupColumn)
	}
	valueIndex := columnIndex(snapshot.Columns, valueColumn)
	if valueIndex < 0 {
		return Snapshot{}, fmt.Errorf("汇总列不存在: %s", valueColumn)
	}

	order := make([]string, 0)
	totals := make(map[string]float64)
	for rowIndex, row := range snapshot.Rows {
		key := row[groupIndex]
		if _, exists := totals[key]; !exists {
			order = append(order, key)
		}
		raw := row[valueIndex]
		var number float64
		if raw != "" {
			parsed, err := parseNumber(raw)
			if err != nil {
				return Snapshot{}, fmt.Errorf(
					"%w: 第 %d 行“%s”的值“%s”无法求和",
					errInvalidNumber, rowIndex+2, valueColumn, raw,
				)
			}
			number = parsed
		}
		totals[key] += number
	}

	grandTotal := 0.0
	for _, total := range totals {
		grandTotal += total
	}
	if math.Abs(grandTotal) < 0.0000005 {
		grandTotal = 0
	}

	withShare := shareColumn != ""
	columns := []string{groupColumn, valueColumn}
	if withShare {
		columns = append(columns, shareColumn)
	}
	rows := make([][]string, 0, len(order))
	for _, key := range order {
		total := totals[key]
		output := []string{key, formatNumber(total)}
		if withShare {
			share := 0.0
			if grandTotal != 0 {
				share = total / grandTotal * 100
			}
			output = append(output, formatPercent(share))
		}
		rows = append(rows, output)
	}
	return Snapshot{Columns: columns, Rows: rows}, nil
}

func PreviewOf(snapshot Snapshot) Snapshot {
	rows := snapshot.Rows
	if len(rows) > previewLimit {
		rows = rows[:previewLimit]
	}
	previewRows := make([][]string, len(rows))
	for i, row := range rows {
		previewRows[i] = append([]string(nil), row...)
	}
	return Snapshot{
		Columns: append([]string(nil), snapshot.Columns...),
		Rows:    previewRows,
	}
}
