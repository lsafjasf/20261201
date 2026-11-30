package main

import "time"

type Store struct {
	SchemaVersion int         `json:"schemaVersion"`
	Documents     []*Document `json:"documents"`
}

type Document struct {
	ID               string     `json:"id"`
	Title            string     `json:"title"`
	CreatedAt        string     `json:"createdAt"`
	CurrentVersionID string     `json:"currentVersionId"`
	Glossary         []string   `json:"glossary"`
	Versions         []*Version `json:"versions"`
}

type Version struct {
	ID        string        `json:"id"`
	Number    int           `json:"number"`
	ParentID  string        `json:"parentId,omitempty"`
	Kind      string        `json:"kind"`
	Label     string        `json:"label"`
	Text      string        `json:"text"`
	Sentences []Sentence    `json:"sentences"`
	CreatedAt string        `json:"createdAt"`
	Change    VersionChange `json:"change"`
}

type VersionChange struct {
	Tone       string `json:"tone,omitempty"`
	Applied    int    `json:"applied,omitempty"`
	Summary    string `json:"summary,omitempty"`
	SourceID   string `json:"sourceVersionId,omitempty"`
	SourceKind string `json:"sourceKind,omitempty"`
}

type Sentence struct {
	ID         string   `json:"id"`
	Text       string   `json:"text"`
	SourceRefs []string `json:"sourceRefs"`
}

type Tone struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Short       string `json:"short"`
	Description string `json:"description"`
}

type Change struct {
	Label string `json:"label"`
	From  string `json:"from"`
	To    string `json:"to"`
	Count int    `json:"count"`
}

type ProtectedItem struct {
	Kind        string `json:"kind"`
	Label       string `json:"label"`
	Value       string `json:"value"`
	Scope       string `json:"scope,omitempty"`
	Occurrences int    `json:"occurrences,omitempty"`
}

type Suggestion struct {
	ID                string          `json:"id"`
	Kind              string          `json:"kind"`
	SentenceIDs       []string        `json:"sentenceIds"`
	OriginalSentences []Sentence      `json:"originalSentences"`
	ProposedSentences []string        `json:"proposedSentences"`
	Reason            string          `json:"reason"`
	Changes           []Change        `json:"changes"`
	Protected         []ProtectedItem `json:"protected"`
	Impact            string          `json:"impact"`
	Changed           bool            `json:"changed"`
}

type AnalyzeResponse struct {
	BaseVersionID string          `json:"baseVersionId"`
	Tone          string          `json:"tone"`
	Items         []Suggestion    `json:"items"`
	Protected     []ProtectedItem `json:"protected"`
	Counts        ProtectionCount `json:"counts"`
}

type ProtectionCount struct {
	Terms     int `json:"terms"`
	Numbers   int `json:"numbers"`
	Quotes    int `json:"quotes"`
	Negations int `json:"negations"`
}

type AnalyzeRequest struct {
	Tone string `json:"tone"`
}

type ApplyRequest struct {
	BaseVersionID string   `json:"baseVersionId"`
	Tone          string   `json:"tone"`
	SuggestionIDs []string `json:"suggestionIds"`
}

type CheckoutRequest struct {
	VersionID string `json:"versionId"`
}

type SourceRequest struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

type BootstrapResponse struct {
	Document *Document `json:"document"`
	Tones    []Tone    `json:"tones"`
}

type APIError struct {
	Error   string `json:"error"`
	Details string `json:"details,omitempty"`
}

func nowStamp() string {
	return time.Now().Format(time.RFC3339)
}
