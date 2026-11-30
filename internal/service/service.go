// Package service holds the application logic: ingestion, mock classification,
// batch archiving with duplicate/conflict handling, retries and rollback.
package service

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"inbox/internal/archive"
	"inbox/internal/classifier"
	"inbox/internal/model"
	"inbox/internal/store"
)

// Sentinel errors mapped to HTTP status codes by the handler layer.
var (
	ErrNotFound     = errors.New("not found")
	ErrInvalidInput = errors.New("invalid input")
	ErrBatchClosed  = errors.New("batch is closed and cannot be modified")
	ErrNothingToRun = errors.New("batch has no runnable items")
)

// Service coordinates the store, classifier and archive filesystem.
type Service struct {
	store *store.Store
	fs    *archive.FS
	opMu  sync.Mutex // serializes batch-level operations
}

// New wires the service together.
func New(st *store.Store, fs *archive.FS) *Service {
	return &Service{store: st, fs: fs}
}

// IngestRequest is the payload for creating an inbox document.
type IngestRequest struct {
	Name string `json:"name"`
	Body string `json:"body"`
}

// Ingest creates a document, runs the mock classifier and records any
// same-name or duplicate-content issues detected against existing documents.
func (s *Service) Ingest(req IngestRequest) (*model.Document, error) {
	if req.Name == "" {
		return nil, fmt.Errorf("%w: document name is required", ErrInvalidInput)
	}

	suggestion := classifier.Classify(req.Name, req.Body)
	hash := contentHash(req.Body)
	now := time.Now().UTC()

	var created *model.Document
	err := s.store.Mutate(func(state *model.State) error {
		issues := detectIssues(state, req.Name, hash, "")
		id := fmt.Sprintf("DOC-%06d", state.NextDocSeq)
		state.NextDocSeq++
		doc := &model.Document{
			ID:        id,
			Name:      req.Name,
			Body:      req.Body,
			Hash:      hash,
			Dir:       suggestion.Dir,
			Priority:  suggestion.Priority,
			Reasons:   suggestion.Reasons,
			Issues:    issues,
			Status:    "inbox",
			CreatedAt: now,
			UpdatedAt: now,
		}
		state.Documents[id] = doc
		created = doc
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := s.fs.WriteInbox(created.ID, created.Name, created.Body); err != nil {
		return nil, err
	}
	return created, nil
}

// ListDocuments returns documents sorted by creation time (newest first).
func (s *Service) ListDocuments() []*model.Document {
	state := s.store.Snapshot()
	docs := make([]*model.Document, 0, len(state.Documents))
	for _, doc := range state.Documents {
		docs = append(docs, doc)
	}
	sort.Slice(docs, func(i, j int) bool {
		return docs[i].CreatedAt.After(docs[j].CreatedAt)
	})
	return docs
}

// ListBatches returns batches sorted by creation time (newest first).
func (s *Service) ListBatches() []*model.Batch {
	state := s.store.Snapshot()
	batches := make([]*model.Batch, 0, len(state.Batches))
	for _, batch := range state.Batches {
		batches = append(batches, batch)
	}
	sort.Slice(batches, func(i, j int) bool {
		return batches[i].CreatedAt.After(batches[j].CreatedAt)
	})
	return batches
}

// GetBatch returns one batch.
func (s *Service) GetBatch(id string) (*model.Batch, error) {
	batch, err := s.store.Batch(id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	return batch, err
}

// GetDocument returns one document.
func (s *Service) GetDocument(id string) (*model.Document, error) {
	doc, err := s.store.Document(id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	return doc, err
}

func contentHash(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}

// detectIssues scans existing documents for same-name or duplicate-content
// collisions. excludeID ignores a document while updating itself.
func detectIssues(state *model.State, name, hash, excludeID string) []string {
	issues := []string{}
	for _, doc := range state.Documents {
		if doc.ID == excludeID {
			continue
		}
		if doc.Hash == hash {
			issues = append(issues, model.IssueDuplicate)
		}
		if doc.Name == name {
			issues = append(issues, model.IssueSameName)
		}
	}
	return dedupe(issues)
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, value := range in {
		if !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}
