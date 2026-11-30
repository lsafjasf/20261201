package app

import "time"

type Rect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

func (r Rect) Union(other Rect) Rect {
	if r.Width == 0 && r.Height == 0 {
		return other
	}
	if other.Width == 0 && other.Height == 0 {
		return r
	}
	x1 := min(r.X, other.X)
	y1 := min(r.Y, other.Y)
	x2 := max(r.X+r.Width, other.X+other.Width)
	y2 := max(r.Y+r.Height, other.Y+other.Height)
	return Rect{X: x1, Y: y1, Width: x2 - x1, Height: y2 - y1}
}

type Segment struct {
	ID   string `json:"id"`
	Page int    `json:"page"`
	Kind string `json:"kind"`
	Text string `json:"text"`
	Box  Rect   `json:"box"`
}

type Page struct {
	Number   int       `json:"number"`
	Label    string    `json:"label"`
	Width    float64   `json:"width"`
	Height   float64   `json:"height"`
	Segments []Segment `json:"segments"`
}

type Document struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	DocNo   string `json:"docNo"`
	Summary string `json:"summary"`
	Pages   []Page `json:"pages"`
}

type SourceRef struct {
	SegmentID string `json:"segmentId"`
	Page      int    `json:"page"`
	Kind      string `json:"kind"`
	Label     string `json:"label"`
	Text      string `json:"text"`
	Rect      Rect   `json:"rect"`
	Merged    bool   `json:"merged,omitempty"`
}

type Cell struct {
	ID             string      `json:"id"`
	Row            int         `json:"row"`
	Col            int         `json:"col"`
	RowSpan        int         `json:"rowSpan"`
	ColSpan        int         `json:"colSpan"`
	Value          string      `json:"value"`
	RawValue       string      `json:"rawValue"`
	Status         string      `json:"status"`
	Confidence     float64     `json:"confidence"`
	Issue          string      `json:"issue,omitempty"`
	Alternatives   []string    `json:"alternatives,omitempty"`
	Sources        []SourceRef `json:"sources"`
	CorrectionID   string      `json:"correctionId,omitempty"`
	CorrectionNote string      `json:"correctionNote,omitempty"`
}

type HeaderOccurrence struct {
	ID         string   `json:"id"`
	Page       int      `json:"page"`
	Label      string   `json:"label"`
	SegmentIDs []string `json:"segmentIds"`
	Rect       Rect     `json:"rect"`
}

type MergedRange struct {
	ID           string      `json:"id"`
	AnchorCellID string      `json:"anchorCellId"`
	Row          int         `json:"row"`
	Col          int         `json:"col"`
	RowSpan      int         `json:"rowSpan"`
	ColSpan      int         `json:"colSpan"`
	Label        string      `json:"label"`
	Sources      []SourceRef `json:"sources"`
}

type Table struct {
	ID                string             `json:"id"`
	DocumentID        string             `json:"documentId"`
	Name              string             `json:"name"`
	RowCount          int                `json:"rowCount"`
	ColCount          int                `json:"colCount"`
	HeaderRows        int                `json:"headerRows"`
	ParserVersion     string             `json:"parserVersion"`
	ParsedAt          time.Time          `json:"parsedAt"`
	ParseRun          int                `json:"parseRun"`
	Cells             []Cell             `json:"cells"`
	Merges            []MergedRange      `json:"merges"`
	HeaderOccurrences []HeaderOccurrence `json:"headerOccurrences"`
}

type Correction struct {
	ID            string    `json:"id"`
	TableID       string    `json:"tableId"`
	Row           int       `json:"row"`
	Col           int       `json:"col"`
	Value         string    `json:"value"`
	Note          string    `json:"note"`
	PreviousValue string    `json:"previousValue"`
	ParserVersion string    `json:"parserVersion"`
	ConfirmedAt   time.Time `json:"confirmedAt"`
}

type State struct {
	SchemaVersion int          `json:"schemaVersion"`
	Documents     []Document   `json:"documents"`
	Tables        []Table      `json:"tables"`
	Corrections   []Correction `json:"corrections"`
}

type Stats struct {
	Cells     int `json:"cells"`
	Pending   int `json:"pending"`
	Confirmed int `json:"confirmed"`
	Merges    int `json:"merges"`
}

type Bootstrap struct {
	Documents []Document `json:"documents"`
	Tables    []Table    `json:"tables"`
	Stats     Stats      `json:"stats"`
}

type CorrectionInput struct {
	Value string `json:"value"`
	Note  string `json:"note"`
}

type CorrectionResult struct {
	Table Table `json:"table"`
	Cell  Cell  `json:"cell"`
	Stats Stats `json:"stats"`
}

type SourceLookup struct {
	QueryRow          int                `json:"queryRow"`
	QueryCol          int                `json:"queryCol"`
	Cell              Cell               `json:"cell"`
	Locations         []SourceRef        `json:"locations"`
	Merge             *MergedRange       `json:"merge,omitempty"`
	HeaderOccurrences []HeaderOccurrence `json:"headerOccurrences"`
}

type ReparseResult struct {
	Table          Table `json:"table"`
	Stats          Stats `json:"stats"`
	PreservedFixes int   `json:"preservedFixes"`
}
