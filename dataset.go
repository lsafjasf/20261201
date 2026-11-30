package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Dataset is an uploaded CSV kept in memory-backed JSON state.
type Dataset struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Columns []Column `json:"columns"`
	Rows    []Row    `json:"rows"`
}

type Column struct {
	Name string `json:"name"`
	Type string `json:"type"` // "number" or "string"
}

type Row []string

func ParseDataset(id, name string, r io.Reader) (*Dataset, error) {
	cr := csv.NewReader(r)
	cr.TrimLeadingSpace = true
	cr.LazyQuotes = true

	header, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("读取 CSV 表头失败: %w", err)
	}
	for i := range header {
		header[i] = strings.TrimSpace(header[i])
	}
	if len(header) == 0 || header[0] == "" {
		return nil, fmt.Errorf("CSV 缺少表头")
	}

	ds := &Dataset{ID: id, Name: name}
	for _, h := range header {
		ds.Columns = append(ds.Columns, Column{Name: h, Type: "string"})
	}

	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("解析 CSV 行失败: %w", err)
		}
		if len(rec) != len(header) {
			return nil, fmt.Errorf("第 %d 行列数(%d)与表头(%d)不一致", len(ds.Rows)+2, len(rec), len(header))
		}
		ds.Rows = append(ds.Rows, Row(rec))
	}
	if len(ds.Rows) == 0 {
		return nil, fmt.Errorf("CSV 没有数据行")
	}
	inferTypes(ds)
	return ds, nil
}

func inferTypes(ds *Dataset) {
	for c := range ds.Columns {
		numeric := true
		for _, row := range ds.Rows {
			v := strings.TrimSpace(row[c])
			if v == "" {
				continue
			}
			if _, err := strconv.ParseFloat(v, 64); err != nil {
				numeric = false
				break
			}
		}
		if numeric {
			ds.Columns[c].Type = "number"
		}
	}
}

func (ds *Dataset) ColumnNames() []string {
	names := make([]string, len(ds.Columns))
	for i, c := range ds.Columns {
		names[i] = c.Name
	}
	return names
}

func (ds *Dataset) ColumnType(name string) (string, bool) {
	for _, c := range ds.Columns {
		if c.Name == name {
			return c.Type, true
		}
	}
	return "", false
}

func (ds *Dataset) colIndex(name string) int {
	for i, c := range ds.Columns {
		if c.Name == name {
			return i
		}
	}
	return -1
}
