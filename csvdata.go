package main

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

const (
	maxCSVRows  = 10000
	maxCSVCols  = 100
	maxCellSize = 4096
)

func ParseCSV(r io.Reader) (Snapshot, error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true

	header, err := reader.Read()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return Snapshot{}, errors.New("CSV 文件为空")
		}
		return Snapshot{}, fmt.Errorf("读取 CSV 表头失败: %w", err)
	}
	header = sanitizeHeader(header)
	if err := validateHeader(header); err != nil {
		return Snapshot{}, err
	}
	if len(header) > maxCSVCols {
		return Snapshot{}, fmt.Errorf("CSV 列数不能超过 %d", maxCSVCols)
	}

	snapshot := Snapshot{Columns: header, Rows: make([][]string, 0, 32)}
	line := 1
	for {
		record, readErr := reader.Read()
		if errors.Is(readErr, io.EOF) {
			break
		}
		line++
		if readErr != nil {
			return Snapshot{}, fmt.Errorf("读取 CSV 第 %d 行失败: %w", line, readErr)
		}
		if len(record) != len(header) {
			return Snapshot{}, fmt.Errorf(
				"CSV 第 %d 行有 %d 列，表头有 %d 列",
				line, len(record), len(header),
			)
		}
		row := make([]string, len(record))
		empty := true
		for i, cell := range record {
			cell = strings.TrimSpace(cell)
			if len(cell) > maxCellSize {
				return Snapshot{}, fmt.Errorf("CSV 第 %d 行第 %d 列内容过长", line, i+1)
			}
			row[i] = cell
			if cell != "" {
				empty = false
			}
		}
		if empty {
			continue
		}
		snapshot.Rows = append(snapshot.Rows, row)
		if len(snapshot.Rows) > maxCSVRows {
			return Snapshot{}, fmt.Errorf("CSV 数据不能超过 %d 行", maxCSVRows)
		}
	}
	if len(snapshot.Rows) == 0 {
		return Snapshot{}, errors.New("CSV 没有数据行")
	}
	return snapshot, nil
}

func sanitizeHeader(header []string) []string {
	out := make([]string, len(header))
	for i, cell := range header {
		cell = strings.TrimSpace(cell)
		if i == 0 {
			cell = strings.TrimPrefix(cell, "\ufeff")
		}
		out[i] = cell
	}
	return out
}

func validateHeader(header []string) error {
	seen := make(map[string]bool, len(header))
	for i, name := range header {
		if name == "" {
			return fmt.Errorf("CSV 第 %d 列表头为空", i+1)
		}
		if seen[name] {
			return fmt.Errorf("CSV 表头重复: %s", name)
		}
		seen[name] = true
	}
	return nil
}

func columnIndex(columns []string, name string) int {
	for i, column := range columns {
		if column == name {
			return i
		}
	}
	return -1
}

func numericColumns(snapshot Snapshot) []string {
	var out []string
	for column := range snapshot.Columns {
		hasValue := false
		valid := true
		for _, row := range snapshot.Rows {
			raw := strings.TrimSpace(row[column])
			if raw == "" {
				continue
			}
			hasValue = true
			if _, err := parseNumber(raw); err != nil {
				valid = false
				break
			}
		}
		if hasValue && valid {
			out = append(out, snapshot.Columns[column])
		}
	}
	return out
}

func parseNumber(raw string) (float64, error) {
	cleaned := strings.TrimSpace(raw)
	cleaned = strings.NewReplacer(",", "", "，", "", "¥", "", "￥", "", "$", "").Replace(cleaned)
	if cleaned == "" {
		return 0, errors.New("空数字")
	}
	value, err := strconv.ParseFloat(cleaned, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("不是有效数字: %s", raw)
	}
	return value, nil
}

func formatNumber(value float64) string {
	if math.Abs(value) < 0.0000005 {
		value = 0
	}
	rounded := math.Round(value*1e6) / 1e6
	return strconv.FormatFloat(rounded, 'f', -1, 64)
}

func formatPercent(value float64) string {
	return strconv.FormatFloat(value, 'f', 2, 64) + "%"
}
