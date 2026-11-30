package main

import "time"

const (
	maxSourceLength = 120_000
	maxNodes        = 120
	maxNodeDepth    = 3
)

type Node struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	CorePoint string `json:"corePoint"`
	Children  []Node `json:"children,omitempty"`
}

type Draft struct {
	Title     string    `json:"title"`
	Thesis    string    `json:"thesis"`
	Outline   []Node    `json:"outline"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type Version struct {
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	Thesis    string    `json:"thesis"`
	Outline   []Node    `json:"outline"`
	CreatedAt time.Time `json:"createdAt"`
	Note      string    `json:"note"`
}

type HistoryEntry struct {
	ID      string    `json:"id"`
	Action  string    `json:"action"`
	Label   string    `json:"label"`
	Detail  string    `json:"detail"`
	At      time.Time `json:"at"`
	Version int       `json:"version,omitempty"`
}

type Article struct {
	ID          string         `json:"id"`
	Source      string         `json:"source"`
	CreatedAt   time.Time      `json:"createdAt"`
	UpdatedAt   time.Time      `json:"updatedAt"`
	LastSavedAt time.Time      `json:"lastSavedAt"`
	Draft       Draft          `json:"draft"`
	Versions    []Version      `json:"versions"`
	History     []HistoryEntry `json:"history"`
	Dirty       bool           `json:"dirty"`
}

type ArticleSummary struct {
	ID            string    `json:"id"`
	Title         string    `json:"title"`
	UpdatedAt     time.Time `json:"updatedAt"`
	VersionCount  int       `json:"versionCount"`
	NodeCount     int       `json:"nodeCount"`
	SourcePreview string    `json:"sourcePreview"`
	Dirty         bool      `json:"dirty"`
}

type articleStore struct {
	Articles []*Article `json:"articles"`
}

type createArticleRequest struct {
	Title  string `json:"title"`
	Source string `json:"source"`
}

type updateDraftRequest struct {
	Title   string `json:"title"`
	Outline []Node `json:"outline"`
	Action  string `json:"action"`
	Detail  string `json:"detail"`
}

type saveVersionRequest struct {
	Title   string `json:"title"`
	Outline []Node `json:"outline"`
	Note    string `json:"note"`
}

type apiError struct {
	Error string `json:"error"`
}
