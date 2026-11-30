package main

import "time"

type Article struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Authors    string   `json:"authors"`
	Year       int      `json:"year"`
	Venue      string   `json:"venue"`
	Abstract   string   `json:"abstract"`
	Keywords   []string `json:"keywords"`
	Themes     []string `json:"themes"`
	Citations  int      `json:"citations"`
	ReadTime   string   `json:"readTime"`
	Status     string   `json:"status"`
	OpenAccess bool     `json:"openAccess"`
}

type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type TopicLink struct {
	ArticleID  string  `json:"articleId"`
	Rationale  string  `json:"rationale"`
	Confidence float64 `json:"confidence"`
}

type Topic struct {
	ID       string      `json:"id"`
	Title    string      `json:"title"`
	Summary  string      `json:"summary"`
	Color    string      `json:"color"`
	Position Point       `json:"position"`
	Links    []TopicLink `json:"links"`
}

type TopicMap struct {
	ID                 string           `json:"id"`
	Title              string           `json:"title"`
	SelectedArticleIDs []string         `json:"selectedArticleIds"`
	Topics             []Topic          `json:"topics"`
	ArticlePositions   map[string]Point `json:"articlePositions"`
	CreatedAt          time.Time        `json:"createdAt"`
	UpdatedAt          time.Time        `json:"updatedAt"`
	Model              string           `json:"model"`
}

type LayoutUpdate struct {
	Topics   []NodePosition `json:"topics"`
	Articles []NodePosition `json:"articles"`
}

type NodePosition struct {
	ID string  `json:"id"`
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
}

type GenerateRequest struct {
	ArticleIDs []string `json:"articleIds"`
	Title      string   `json:"title"`
}

type MergeRequest struct {
	SourceID string `json:"sourceId"`
	TargetID string `json:"targetId"`
}
