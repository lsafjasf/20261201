package domain

import "time"

type Source string

const (
	SourceModel  Source = "model"
	SourceManual Source = "manual"
)

type FieldKey string

const (
	FieldNeeds      FieldKey = "needs"
	FieldObjection  FieldKey = "objections"
	FieldBudget     FieldKey = "budget"
	FieldTimeline   FieldKey = "timeline"
	FieldNextAction FieldKey = "next_action"
)

var FieldOrder = []FieldKey{
	FieldNeeds,
	FieldObjection,
	FieldBudget,
	FieldTimeline,
	FieldNextAction,
}

var FieldLabels = map[FieldKey]string{
	FieldNeeds:      "需求",
	FieldObjection:  "异议",
	FieldBudget:     "预算",
	FieldTimeline:   "时间",
	FieldNextAction: "下一步动作",
}

type Evidence struct {
	SegmentID string `json:"segmentId"`
	Speaker   string `json:"speaker"`
	Quote     string `json:"quote"`
	StartRune int    `json:"startRune"`
	EndRune   int    `json:"endRune"`
	StartMs   int    `json:"startMs"`
	EndMs     int    `json:"endMs"`
	Version   int    `json:"version"`
}

type Field struct {
	Key        FieldKey  `json:"key"`
	Label      string    `json:"label"`
	Value      string    `json:"value"`
	Source     Source    `json:"source"`
	Confidence float64   `json:"confidence"`
	Locked     bool      `json:"locked"`
	Evidence   *Evidence `json:"evidence,omitempty"`
	Revision   int       `json:"revision"`
	UpdatedAt  string    `json:"updatedAt"`
	UpdatedBy  string    `json:"updatedBy"`
}

type Segment struct {
	ID      string `json:"id"`
	Speaker string `json:"speaker"`
	StartMs int    `json:"startMs"`
	EndMs   int    `json:"endMs"`
	Text    string `json:"text"`
}

type TranscriptVersion struct {
	Number     int       `json:"number"`
	Filename   string    `json:"filename"`
	UploadedAt string    `json:"uploadedAt"`
	Segments   []Segment `json:"segments"`
}

type AuditEntry struct {
	ID       int      `json:"id"`
	At       string   `json:"at"`
	Type     string   `json:"type"`
	FieldKey FieldKey `json:"fieldKey,omitempty"`
	Message  string   `json:"message"`
	Version  int      `json:"version,omitempty"`
}

type Call struct {
	ID             string              `json:"id"`
	Title          string              `json:"title"`
	Customer       string              `json:"customer"`
	Company        string              `json:"company"`
	Owner          string              `json:"owner"`
	CreatedAt      string              `json:"createdAt"`
	UpdatedAt      string              `json:"updatedAt"`
	CurrentVersion int                 `json:"currentVersion"`
	Fields         []Field             `json:"fields"`
	Versions       []TranscriptVersion `json:"versions"`
	Audit          []AuditEntry        `json:"audit"`
}

type CallSummary struct {
	ID             string  `json:"id"`
	Title          string  `json:"title"`
	Customer       string  `json:"customer"`
	Company        string  `json:"company"`
	Owner          string  `json:"owner"`
	UpdatedAt      string  `json:"updatedAt"`
	CurrentVersion int     `json:"currentVersion"`
	Fields         []Field `json:"fields"`
}

type Data struct {
	Calls []Call `json:"calls"`
}

func NewField(key FieldKey, value string, source Source, confidence float64, evidence *Evidence) Field {
	return Field{
		Key:        key,
		Label:      FieldLabels[key],
		Value:      value,
		Source:     source,
		Confidence: confidence,
		Evidence:   evidence,
		Revision:   1,
		UpdatedAt:  Now(),
		UpdatedBy:  "mock-extractor",
	}
}

func EmptyFields() []Field {
	fields := make([]Field, 0, len(FieldOrder))
	for _, key := range FieldOrder {
		fields = append(fields, NewField(key, "", SourceModel, 0, nil))
	}
	return fields
}

func Now() string {
	return time.Now().UTC().Format(time.RFC3339)
}
