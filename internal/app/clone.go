package app

func cloneDocuments(documents []Document) []Document {
	if documents == nil {
		return []Document{}
	}
	result := make([]Document, len(documents))
	for i, doc := range documents {
		result[i] = doc
		result[i].Pages = make([]Page, len(doc.Pages))
		for j, page := range doc.Pages {
			result[i].Pages[j] = page
			result[i].Pages[j].Segments = append([]Segment(nil), page.Segments...)
		}
	}
	return result
}

func cloneTables(tables []Table) []Table {
	if tables == nil {
		return []Table{}
	}
	result := make([]Table, len(tables))
	for i, table := range tables {
		result[i] = cloneTable(table)
	}
	return result
}

func cloneTable(table Table) Table {
	cells := table.Cells
	table.Cells = make([]Cell, len(cells))
	for i, cell := range cells {
		table.Cells[i] = cloneCell(cell)
	}
	table.HeaderOccurrences = cloneHeaders(table.HeaderOccurrences)
	merges := table.Merges
	table.Merges = make([]MergedRange, len(merges))
	for i, merged := range merges {
		table.Merges[i] = merged
		table.Merges[i].Sources = cloneRefs(merged.Sources)
	}
	return table
}

func cloneCell(cell Cell) Cell {
	cell.Sources = cloneRefs(cell.Sources)
	cell.Alternatives = append([]string(nil), cell.Alternatives...)
	return cell
}

func cloneRefs(refs []SourceRef) []SourceRef {
	if refs == nil {
		return []SourceRef{}
	}
	return append([]SourceRef(nil), refs...)
}

func cloneHeaders(headers []HeaderOccurrence) []HeaderOccurrence {
	if headers == nil {
		return []HeaderOccurrence{}
	}
	result := make([]HeaderOccurrence, len(headers))
	for i, header := range headers {
		result[i] = header
		result[i].SegmentIDs = append([]string(nil), header.SegmentIDs...)
	}
	return result
}
