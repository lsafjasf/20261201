package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

var (
	ErrNotFound = errors.New("not found")
	ErrInvalid  = errors.New("invalid input")
)

type Service struct {
	mu        sync.RWMutex
	seed      Seed
	state     State
	statePath string
	parser    MockParser
	now       func() time.Time
}

func LoadSeed(path string) (Seed, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Seed{}, fmt.Errorf("read seed: %w", err)
	}
	var seed Seed
	if err := json.Unmarshal(data, &seed); err != nil {
		return Seed{}, fmt.Errorf("decode seed: %w", err)
	}
	return seed, nil
}

func OpenService(seed Seed, statePath string) (*Service, error) {
	return openService(seed, statePath, time.Now)
}

func openService(seed Seed, statePath string, now func() time.Time) (*Service, error) {
	service := &Service{
		seed:      seed,
		statePath: statePath,
		parser:    MockParser{Version: "local-mock-v1"},
		now:       now,
	}
	state, err := loadState(statePath)
	if err == nil {
		service.state = state
		if len(service.state.Documents) == 0 {
			service.state.Documents = cloneDocuments(seed.Documents)
		}
		return service, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	tables, err := service.parser.Parse(seed, service.now())
	if err != nil {
		return nil, err
	}
	service.state = State{
		SchemaVersion: 1,
		Documents:     cloneDocuments(seed.Documents),
		Tables:        tables,
		Corrections:   []Correction{},
	}
	if err := service.saveLocked(); err != nil {
		return nil, err
	}
	return service, nil
}

func loadState(path string) (State, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return State{}, err
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}, fmt.Errorf("decode state: %w", err)
	}
	if state.SchemaVersion == 0 {
		state.SchemaVersion = 1
	}
	if state.Corrections == nil {
		state.Corrections = []Correction{}
	}
	return state, nil
}

func (s *Service) Bootstrap() Bootstrap {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return Bootstrap{
		Documents: cloneDocuments(s.state.Documents),
		Tables:    cloneTables(s.state.Tables),
		Stats:     tableStats(s.state.Tables),
	}
}

func (s *Service) Table(id string) (Table, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	table, ok := tableByID(s.state.Tables, id)
	if !ok {
		return Table{}, fmt.Errorf("%w: table %s", ErrNotFound, id)
	}
	return cloneTable(*table), nil
}

func (s *Service) Source(tableID string, row, col int) (SourceLookup, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	table, ok := tableByID(s.state.Tables, tableID)
	if !ok {
		return SourceLookup{}, fmt.Errorf("%w: table %s", ErrNotFound, tableID)
	}
	cell, ok := cellAt(table, row, col)
	if !ok {
		return SourceLookup{}, fmt.Errorf("%w: cell %d:%d", ErrNotFound, row, col)
	}
	result := SourceLookup{
		QueryRow:          row,
		QueryCol:          col,
		Cell:              cloneCell(*cell),
		Locations:         cloneRefs(cell.Sources),
		HeaderOccurrences: cloneHeaders(table.HeaderOccurrences),
	}
	for _, merged := range table.Merges {
		if merged.AnchorCellID == cell.ID {
			copy := merged
			copy.Sources = cloneRefs(merged.Sources)
			result.Merge = &copy
			break
		}
	}
	return result, nil
}

func (s *Service) UpdateCell(tableID string, row, col int, input CorrectionInput) (CorrectionResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	table, ok := tableByID(s.state.Tables, tableID)
	if !ok {
		return CorrectionResult{}, fmt.Errorf("%w: table %s", ErrNotFound, tableID)
	}
	cell, ok := cellAt(table, row, col)
	if !ok {
		return CorrectionResult{}, fmt.Errorf("%w: cell %d:%d", ErrNotFound, row, col)
	}
	value := strings.TrimSpace(input.Value)
	note := strings.TrimSpace(input.Note)
	if utf8.RuneCountInString(value) > 4096 {
		return CorrectionResult{}, fmt.Errorf("%w: value is too long", ErrInvalid)
	}
	if utf8.RuneCountInString(note) > 1000 {
		return CorrectionResult{}, fmt.Errorf("%w: note is too long", ErrInvalid)
	}
	correction := Correction{
		ID:            fmt.Sprintf("fix-%04d", len(s.state.Corrections)+1),
		TableID:       tableID,
		Row:           cell.Row,
		Col:           cell.Col,
		Value:         value,
		Note:          note,
		PreviousValue: cell.Value,
		ParserVersion: table.ParserVersion,
		ConfirmedAt:   s.now().UTC(),
	}
	s.state.Corrections = append(s.state.Corrections, correction)
	applyCorrection(cell, correction)
	if err := s.saveLocked(); err != nil {
		return CorrectionResult{}, err
	}
	return CorrectionResult{
		Table: cloneTable(*table),
		Cell:  cloneCell(*cell),
		Stats: tableStats(s.state.Tables),
	}, nil
}

func (s *Service) ReparseTable(tableID string) (ReparseResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	oldIndex := -1
	for i := range s.state.Tables {
		if s.state.Tables[i].ID == tableID {
			oldIndex = i
			break
		}
	}
	if oldIndex < 0 {
		return ReparseResult{}, fmt.Errorf("%w: table %s", ErrNotFound, tableID)
	}

	parsed, err := s.parser.Parse(s.seed, s.now())
	if err != nil {
		return ReparseResult{}, err
	}
	var next *Table
	for i := range parsed {
		if parsed[i].ID == tableID {
			next = &parsed[i]
			break
		}
	}
	if next == nil {
		return ReparseResult{}, fmt.Errorf("%w: table %s in mock result", ErrNotFound, tableID)
	}
	next.ParseRun = s.state.Tables[oldIndex].ParseRun + 1
	preserved := applyCorrectionsToTable(next, s.state.Corrections)
	s.state.Tables[oldIndex] = *next
	s.state.Documents = cloneDocuments(s.seed.Documents)
	if err := s.saveLocked(); err != nil {
		return ReparseResult{}, err
	}
	return ReparseResult{
		Table:          cloneTable(*next),
		Stats:          tableStats(s.state.Tables),
		PreservedFixes: preserved,
	}, nil
}

func (s *Service) saveLocked() error {
	if s.statePath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.statePath), 0o755); err != nil {
		return fmt.Errorf("create state directory: %w", err)
	}
	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	data = append(data, '\n')
	tempPath := s.statePath + ".tmp"
	if err := os.WriteFile(tempPath, data, 0o644); err != nil {
		return fmt.Errorf("write state: %w", err)
	}
	if err := os.Rename(tempPath, s.statePath); err != nil {
		return fmt.Errorf("replace state: %w", err)
	}
	return nil
}

func applyCorrectionsToTable(table *Table, corrections []Correction) int {
	latest := make(map[string]Correction)
	for _, correction := range corrections {
		if correction.TableID == table.ID {
			latest[coordinateKey(correction.Row, correction.Col)] = correction
		}
	}
	applied := 0
	present := make(map[string]bool, len(table.Cells))
	for i := range table.Cells {
		cell := &table.Cells[i]
		key := coordinateKey(cell.Row, cell.Col)
		present[key] = true
		correction, ok := latest[key]
		if !ok {
			continue
		}
		applyCorrection(cell, correction)
		applied++
	}
	for key, correction := range latest {
		if present[key] {
			continue
		}
		table.Cells = append(table.Cells, Cell{
			ID:             cellID(table.ID, correction.Row, correction.Col),
			Row:            correction.Row,
			Col:            correction.Col,
			RowSpan:        1,
			ColSpan:        1,
			Value:          correction.Value,
			Status:         "confirmed",
			Confidence:     1,
			Issue:          "重解析后原坐标缺失，已保留人工修正",
			Sources:        []SourceRef{},
			CorrectionID:   correction.ID,
			CorrectionNote: correction.Note,
		})
		table.RowCount = max(table.RowCount, correction.Row+1)
		table.ColCount = max(table.ColCount, correction.Col+1)
		applied++
	}
	sort.Slice(table.Cells, func(i, j int) bool {
		if table.Cells[i].Row == table.Cells[j].Row {
			return table.Cells[i].Col < table.Cells[j].Col
		}
		return table.Cells[i].Row < table.Cells[j].Row
	})
	return applied
}

func applyCorrection(cell *Cell, correction Correction) {
	cell.Value = correction.Value
	cell.Status = "confirmed"
	cell.Confidence = 1
	cell.CorrectionID = correction.ID
	cell.CorrectionNote = correction.Note
}

func coordinateKey(row, col int) string {
	return fmt.Sprintf("%d:%d", row, col)
}

func tableByID(tables []Table, id string) (*Table, bool) {
	for i := range tables {
		if tables[i].ID == id {
			return &tables[i], true
		}
	}
	return nil, false
}

func cellAt(table *Table, row, col int) (*Cell, bool) {
	for i := range table.Cells {
		cell := &table.Cells[i]
		if row >= cell.Row && row < cell.Row+cell.RowSpan &&
			col >= cell.Col && col < cell.Col+cell.ColSpan {
			return cell, true
		}
	}
	return nil, false
}

func tableStats(tables []Table) Stats {
	var stats Stats
	for _, table := range tables {
		stats.Cells += len(table.Cells)
		stats.Merges += len(table.Merges)
		for _, cell := range table.Cells {
			switch cell.Status {
			case "pending":
				stats.Pending++
			case "confirmed":
				stats.Confirmed++
			}
		}
	}
	return stats
}
