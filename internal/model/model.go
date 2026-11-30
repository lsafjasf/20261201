// Package model defines the AI summary model boundary.
//
// The application never calls an external model provider: the production
// wiring uses the deterministic local mock below, and the HTTP client is
// restricted to loopback addresses so misconfiguration cannot send document
// content off-host.
package model

import "context"

const (
	Added    = "added"
	Removed  = "removed"
	Modified = "modified"
)

// Change is one diff row that needs a summary.
type Change struct {
	RowID      int     `json:"rowId"`
	Type       string  `json:"type"`
	OldPreview string  `json:"oldPreview,omitempty"`
	NewPreview string  `json:"newPreview,omitempty"`
	Similarity float64 `json:"similarity,omitempty"`
}

// Summary is the model-produced description of one change row.
type Summary struct {
	RowID  int    `json:"rowId"`
	Type   string `json:"type"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Model  string `json:"model"`
}

// Request is the model input for one comparison.
type Request struct {
	OldName string   `json:"oldName"`
	NewName string   `json:"newName"`
	Changes []Change `json:"changes"`
}

// Client is the model boundary used by the application.
type Client interface {
	Summarize(ctx context.Context, req Request) ([]Summary, error)
}
