package app

import (
	"fmt"
	"sort"
	"time"
)

type Seed struct {
	Documents  []Document  `json:"documents"`
	MockTables []MockTable `json:"mockTables"`
}

type MockTable struct {
	ID                string          `json:"id"`
	DocumentID        string          `json:"documentId"`
	Name              string          `json:"name"`
	RowCount          int             `json:"rowCount"`
	ColCount          int             `json:"colCount"`
	HeaderRows        int             `json:"headerRows"`
	Cells             []MockCell      `json:"cells"`
	HeaderOccurrences []MockHeaderRef `json:"headerOccurrences"`
}

type MockCell struct {
	Row            int      `json:"row"`
	Col            int      `json:"col"`
	RowSpan        int      `json:"rowSpan"`
	ColSpan        int      `json:"colSpan"`
	Value          string   `json:"value"`
	RawValue       string   `json:"rawValue"`
	Confidence     float64  `json:"confidence"`
	NeedsReview    bool     `json:"needsReview"`
	Issue          string   `json:"issue"`
	Alternatives   []string `json:"alternatives"`
	SourceSegments []string `json:"sourceSegments"`
}

type MockHeaderRef struct {
	ID         string   `json:"id"`
	Page       int      `json:"page"`
	Label      string   `json:"label"`
	SegmentIDs []string `json:"segmentIds"`
}

type MockParser struct {
	Version string
}

func (p MockParser) Parse(seed Seed, now time.Time) ([]Table, error) {
	if p.Version == "" {
		p.Version = "local-mock-v1"
	}
	segments := make(map[string]Segment)
	documents := make(map[string]bool)
	for _, doc := range seed.Documents {
		documents[doc.ID] = true
		for _, page := range doc.Pages {
			for _, segment := range page.Segments {
				if segment.ID == "" {
					return nil, fmt.Errorf("segment in %s has no id", doc.ID)
				}
				if _, exists := segments[segment.ID]; exists {
					return nil, fmt.Errorf("duplicate segment id %q", segment.ID)
				}
				segments[segment.ID] = segment
			}
		}
	}

	tables := make([]Table, 0, len(seed.MockTables))
	for _, mock := range seed.MockTables {
		if !documents[mock.DocumentID] {
			return nil, fmt.Errorf("table %s references unknown document %s", mock.ID, mock.DocumentID)
		}
		if mock.RowCount < 1 || mock.ColCount < 1 {
			return nil, fmt.Errorf("table %s has invalid dimensions", mock.ID)
		}
		table := Table{
			ID:                mock.ID,
			DocumentID:        mock.DocumentID,
			Name:              mock.Name,
			RowCount:          mock.RowCount,
			ColCount:          mock.ColCount,
			HeaderRows:        mock.HeaderRows,
			ParserVersion:     p.Version,
			ParsedAt:          now.UTC(),
			ParseRun:          1,
			Cells:             make([]Cell, 0, len(mock.Cells)),
			Merges:            make([]MergedRange, 0),
			HeaderOccurrences: make([]HeaderOccurrence, 0, len(mock.HeaderOccurrences)),
		}
		for _, source := range mock.Cells {
			cell, err := buildCell(mock, source, segments)
			if err != nil {
				return nil, err
			}
			table.Cells = append(table.Cells, cell)
			if cell.RowSpan > 1 || cell.ColSpan > 1 {
				table.Merges = append(table.Merges, mergedRangeFor(cell, mock.HeaderRows))
			}
		}
		for _, header := range mock.HeaderOccurrences {
			occurrence, err := buildHeaderOccurrence(header, segments)
			if err != nil {
				return nil, err
			}
			table.HeaderOccurrences = append(table.HeaderOccurrences, occurrence)
		}
		tables = append(tables, table)
	}
	return tables, nil
}

func buildCell(table MockTable, source MockCell, segments map[string]Segment) (Cell, error) {
	if source.Row < 0 || source.Col < 0 {
		return Cell{}, fmt.Errorf("table %s has negative cell coordinate", table.ID)
	}
	rowSpan := source.RowSpan
	if rowSpan == 0 {
		rowSpan = 1
	}
	colSpan := source.ColSpan
	if colSpan == 0 {
		colSpan = 1
	}
	if rowSpan < 1 || colSpan < 1 {
		return Cell{}, fmt.Errorf("table %s cell %d:%d has invalid span", table.ID, source.Row, source.Col)
	}
	confidence := source.Confidence
	if confidence == 0 {
		confidence = 0.99
	}
	if confidence < 0 {
		confidence = 0
	}
	if confidence > 1 {
		confidence = 1
	}
	rawValue := source.RawValue
	if rawValue == "" {
		rawValue = source.Value
	}
	status := "ok"
	issue := source.Issue
	if source.NeedsReview || issue != "" {
		status = "pending"
	}
	refs, err := sourceRefs(table, source, rowSpan, colSpan, segments)
	if err != nil {
		return Cell{}, err
	}
	if len(refs) == 0 && status == "ok" {
		status = "pending"
		issue = "未定位到原始页段"
	}
	return Cell{
		ID:           cellID(table.ID, source.Row, source.Col),
		Row:          source.Row,
		Col:          source.Col,
		RowSpan:      rowSpan,
		ColSpan:      colSpan,
		Value:        source.Value,
		RawValue:     rawValue,
		Status:       status,
		Confidence:   confidence,
		Issue:        issue,
		Alternatives: source.Alternatives,
		Sources:      refs,
	}, nil
}

func sourceRefs(
	table MockTable,
	source MockCell,
	rowSpan, colSpan int,
	segments map[string]Segment,
) ([]SourceRef, error) {
	refs := make([]SourceRef, 0, len(source.SourceSegments))
	foundSegments := make([]Segment, 0, len(source.SourceSegments))
	for _, id := range source.SourceSegments {
		segment, ok := segments[id]
		if !ok {
			return nil, fmt.Errorf("table %s cell %d:%d references unknown segment %s",
				table.ID, source.Row, source.Col, id)
		}
		foundSegments = append(foundSegments, segment)
	}
	sort.Slice(foundSegments, func(i, j int) bool {
		if foundSegments[i].Page == foundSegments[j].Page {
			if foundSegments[i].Box.Y == foundSegments[j].Box.Y {
				return foundSegments[i].Box.X < foundSegments[j].Box.X
			}
			return foundSegments[i].Box.Y < foundSegments[j].Box.Y
		}
		return foundSegments[i].Page < foundSegments[j].Page
	})
	merged := rowSpan > 1 || colSpan > 1
	isHeader := source.Row < table.HeaderRows
	primaryHeaderPage := 0
	if isHeader && len(foundSegments) > 0 {
		primaryHeaderPage = foundSegments[0].Page
	}
	for _, segment := range foundSegments {
		kind := "cell"
		label := fmt.Sprintf("页%d 原始单元格", segment.Page)
		switch {
		case isHeader && merged && segment.Page != primaryHeaderPage:
			kind = "merged-header-continuation"
			label = fmt.Sprintf("页%d 续页表头（合并单元格）", segment.Page)
		case isHeader && segment.Page != primaryHeaderPage:
			kind = "header-continuation"
			label = fmt.Sprintf("页%d 续页表头", segment.Page)
		case isHeader && merged:
			kind = "merged-header"
			label = fmt.Sprintf("页%d 起始表头（合并单元格）", segment.Page)
		case isHeader:
			kind = "header"
			label = fmt.Sprintf("页%d 起始表头", segment.Page)
		case merged:
			kind = "merged-cell"
			label = fmt.Sprintf("页%d 合并单元格（%d×%d）", segment.Page, rowSpan, colSpan)
		}
		refs = append(refs, SourceRef{
			SegmentID: segment.ID,
			Page:      segment.Page,
			Kind:      kind,
			Label:     label,
			Text:      segment.Text,
			Rect:      segment.Box,
			Merged:    merged,
		})
	}
	return refs, nil
}

func buildHeaderOccurrence(source MockHeaderRef, segments map[string]Segment) (HeaderOccurrence, error) {
	result := HeaderOccurrence{
		ID:         source.ID,
		Page:       source.Page,
		Label:      source.Label,
		SegmentIDs: append([]string(nil), source.SegmentIDs...),
	}
	for _, id := range source.SegmentIDs {
		segment, ok := segments[id]
		if !ok {
			return HeaderOccurrence{}, fmt.Errorf("header occurrence %s references unknown segment %s", source.ID, id)
		}
		result.Rect = result.Rect.Union(segment.Box)
	}
	return result, nil
}

func mergedRangeFor(cell Cell, headerRows int) MergedRange {
	label := "数据合并区"
	if cell.Row < headerRows {
		label = "表头合并区"
	}
	return MergedRange{
		ID:           "merge-" + cell.ID,
		AnchorCellID: cell.ID,
		Row:          cell.Row,
		Col:          cell.Col,
		RowSpan:      cell.RowSpan,
		ColSpan:      cell.ColSpan,
		Label:        label,
		Sources:      append([]SourceRef(nil), cell.Sources...),
	}
}

func cellID(tableID string, row, col int) string {
	return fmt.Sprintf("%s:r%dc%d", tableID, row, col)
}
