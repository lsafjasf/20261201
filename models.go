package main

import "time"

type Snapshot struct {
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
}

func (s Snapshot) Clone() Snapshot {
	out := Snapshot{
		Columns: append([]string(nil), s.Columns...),
		Rows:    make([][]string, len(s.Rows)),
	}
	for i, row := range s.Rows {
		out.Rows[i] = append([]string(nil), row...)
	}
	return out
}

type PlanStep struct {
	Operation string `json:"operation"`
	Label     string `json:"label"`
	Column    string `json:"column,omitempty"`
}

type OperationPlan struct {
	Kind          string     `json:"kind"`
	Title         string     `json:"title"`
	Summary       string     `json:"summary"`
	GroupBy       string     `json:"groupBy"`
	ValueColumn   string     `json:"valueColumn"`
	AddShare      bool       `json:"addShare"`
	ShareColumn   string     `json:"shareColumn,omitempty"`
	OutputColumns []string   `json:"outputColumns"`
	Steps         []PlanStep `json:"steps"`
}

type Question struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Options []string `json:"options"`
}

type PlanError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
}

type PlanResult struct {
	Status      string         `json:"status"`
	PlanID      string         `json:"planId,omitempty"`
	BaseVersion int            `json:"baseVersion,omitempty"`
	Plan        *OperationPlan `json:"plan,omitempty"`
	Preview     *Snapshot      `json:"preview,omitempty"`
	PreviewRows int            `json:"previewRows,omitempty"`
	TotalRows   int            `json:"totalRows,omitempty"`
	Questions   []Question     `json:"questions,omitempty"`
	Errors      []PlanError    `json:"errors,omitempty"`
}

type TableVersion struct {
	Version   int            `json:"version"`
	CreatedAt string         `json:"createdAt"`
	Label     string         `json:"label"`
	Prompt    string         `json:"prompt,omitempty"`
	Plan      *OperationPlan `json:"plan,omitempty"`
	Snapshot  Snapshot       `json:"snapshot"`
}

type TableDocument struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	CreatedAt      string         `json:"createdAt"`
	UpdatedAt      string         `json:"updatedAt"`
	CurrentVersion int            `json:"currentVersion"`
	Versions       []TableVersion `json:"versions"`
}

func (t *TableDocument) Current() Snapshot {
	return t.Versions[t.CurrentVersion-1].Snapshot
}

type VersionSummary struct {
	Version   int    `json:"version"`
	CreatedAt string `json:"createdAt"`
	Label     string `json:"label"`
	Prompt    string `json:"prompt,omitempty"`
	Current   bool   `json:"current"`
}

type TableView struct {
	ID        string           `json:"id"`
	Name      string           `json:"name"`
	Version   int              `json:"version"`
	UpdatedAt string           `json:"updatedAt"`
	Columns   []string         `json:"columns"`
	Rows      [][]string       `json:"rows"`
	RowCount  int              `json:"rowCount"`
	CanUndo   bool             `json:"canUndo"`
	History   []VersionSummary `json:"history"`
}

func NewTableView(t *TableDocument) TableView {
	current := t.Current().Clone()
	history := make([]VersionSummary, 0, t.CurrentVersion)
	for i := 0; i < t.CurrentVersion; i++ {
		v := t.Versions[i]
		history = append(history, VersionSummary{
			Version:   v.Version,
			CreatedAt: v.CreatedAt,
			Label:     v.Label,
			Prompt:    v.Prompt,
			Current:   v.Version == t.CurrentVersion,
		})
	}
	return TableView{
		ID:        t.ID,
		Name:      t.Name,
		Version:   t.CurrentVersion,
		UpdatedAt: t.UpdatedAt,
		Columns:   current.Columns,
		Rows:      current.Rows,
		RowCount:  len(current.Rows),
		CanUndo:   t.CurrentVersion > 1,
		History:   history,
	}
}

type TableSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     int    `json:"version"`
	RowCount    int    `json:"rowCount"`
	ColumnCount int    `json:"columnCount"`
	UpdatedAt   string `json:"updatedAt"`
}

type PendingPlan struct {
	ID          string         `json:"id"`
	TableID     string         `json:"tableId"`
	BaseVersion int            `json:"baseVersion"`
	CreatedAt   string         `json:"createdAt"`
	Prompt      string         `json:"prompt"`
	Plan        *OperationPlan `json:"plan"`
}

type ErrorResponse struct {
	Error APIError `json:"error"`
}

type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func nowRFC3339() string {
	return time.Now().UTC().Format(time.RFC3339)
}
