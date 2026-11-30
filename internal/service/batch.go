package service

import (
	"errors"
	"fmt"
	"time"

	"inbox/internal/archive"
	"inbox/internal/classifier"
	"inbox/internal/model"
)

// CreateBatch opens a new batch with a stable ID and pending item results for
// the requested inbox documents.
func (s *Service) CreateBatch(documentIDs []string) (*model.Batch, error) {
	if len(documentIDs) == 0 {
		return nil, fmt.Errorf("%w: at least one document is required", ErrInvalidInput)
	}

	now := time.Now().UTC()
	var created *model.Batch
	err := s.store.Mutate(func(state *model.State) error {
		ids := dedupe(documentIDs)
		results := make([]model.ItemResult, 0, len(ids))
		for _, id := range ids {
			doc, ok := state.Documents[id]
			if !ok {
				return fmt.Errorf("%w: document %s does not exist", ErrInvalidInput, id)
			}
			if doc.Status != "inbox" {
				return fmt.Errorf("%w: document %s is not in the inbox", ErrInvalidInput, id)
			}
			results = append(results, model.ItemResult{
				DocumentID: doc.ID,
				Name:       doc.Name,
				Status:     model.ItemPending,
				TargetDir:  doc.Dir,
				Priority:   doc.Priority,
			})
		}

		batchID := batchNumber(state.NextBatchSeq)
		state.NextBatchSeq++
		batch := &model.Batch{
			ID:        batchID,
			Status:    model.BatchPartial,
			ItemIDs:   ids,
			Results:   results,
			CreatedAt: now,
			UpdatedAt: now,
		}
		state.Batches[batchID] = batch
		created = batch
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// RunBatch executes pending items on the first run and failed items on retry.
// Successfully archived and skipped items are preserved, so a partial failure
// never rolls back work that already completed.
func (s *Service) RunBatch(batchID string) (*model.Batch, error) {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	var summary *model.Batch
	err := s.store.Mutate(func(state *model.State) error {
		batch, ok := state.Batches[batchID]
		if !ok {
			return ErrNotFound
		}
		if batch.Status == model.BatchRolledBack {
			return ErrBatchClosed
		}

		now := time.Now().UTC()
		runnable := 0
		for index := range batch.Results {
			result := &batch.Results[index]
			if result.Status != model.ItemPending && result.Status != model.ItemFailed {
				continue
			}
			runnable++
			s.processItem(state, batch, result, now)
		}
		if runnable == 0 {
			return ErrNothingToRun
		}

		batch.UpdatedAt = now
		finished := now
		batch.FinishedAt = &finished
		if hasStatus(batch.Results, model.ItemFailed) {
			batch.Status = model.BatchPartial
		} else {
			batch.Status = model.BatchCompleted
		}
		summary = batch
		return nil
	})
	if err != nil {
		return nil, err
	}
	return summary, nil
}

// processItem handles one document: duplicate detection, conflict routing and
// the physical archive move, recording a precise outcome either way.
func (s *Service) processItem(state *model.State, batch *model.Batch, result *model.ItemResult, now time.Time) {
	doc, ok := state.Documents[result.DocumentID]
	result.Attempts++
	if !ok || doc.Status != "inbox" {
		result.Status = model.ItemFailed
		result.Reason = "document is no longer in the inbox"
		result.UpdatedAt = now
		return
	}

	// Re-evaluate same-name issues against current documents.
	doc.Issues = detectIssues(state, doc.Name, doc.Hash, doc.ID)
	suggestion := classifier.Classify(doc.Name, doc.Body)
	doc.Dir = suggestion.Dir
	doc.Priority = suggestion.Priority
	doc.Reasons = suggestion.Reasons
	result.TargetDir = suggestion.Dir
	result.Priority = suggestion.Priority

	// Duplicate content wins: only content already archived counts as the
	// canonical copy, so two inbox copies still let one of them archive.
	if hasArchivedDuplicate(state, doc) {
		doc.Issues = appendUnique(doc.Issues, model.IssueDuplicate)
		result.Status = model.ItemSkipped
		result.Issue = model.IssueDuplicate
		result.Reason = "duplicate content already exists; the inbox copy is retained"
		result.UpdatedAt = now
		doc.UpdatedAt = now
		return
	}

	targetDir := suggestion.Dir
	if suggestion.Conflict {
		targetDir = model.ReviewDir
		doc.Issues = appendUnique(doc.Issues, model.IssueConflict)
	}

	storedName, err := s.fs.Store(doc.ID, doc.Name, targetDir)
	if err != nil {
		result.Status = model.ItemFailed
		result.Reason = err.Error()
		if errors.Is(err, archive.ErrInjected) {
			result.Issue = "io_error"
		}
		result.UpdatedAt = now
		doc.UpdatedAt = now
		return
	}

	doc.Status = "archived"
	doc.UpdatedAt = now
	result.StoredName = storedName
	result.TargetDir = targetDir
	result.UpdatedAt = now
	if targetDir == model.ReviewDir {
		result.Status = model.ItemReview
		result.Issue = model.IssueConflict
		result.Reason = "classification conflict routed to review"
	} else {
		result.Status = model.ItemArchived
		if hasIssue(doc.Issues, model.IssueSameName) {
			result.Issue = model.IssueSameName
			result.Reason = "same-name collision; archived with a numeric suffix"
		} else {
			result.Issue = ""
			result.Reason = "archived to " + targetDir
		}
	}
}

// RollbackBatch undoes every archive move performed by the batch and returns
// the documents to the inbox. The batch and its result history are kept.
func (s *Service) RollbackBatch(batchID string) (*model.Batch, error) {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	var summary *model.Batch
	err := s.store.Mutate(func(state *model.State) error {
		batch, ok := state.Batches[batchID]
		if !ok {
			return ErrNotFound
		}
		if batch.Status == model.BatchRolledBack {
			return ErrBatchClosed
		}

		now := time.Now().UTC()
		for index := range batch.Results {
			result := &batch.Results[index]
			doc := state.Documents[result.DocumentID]
			switch result.Status {
			case model.ItemArchived, model.ItemReview:
				if err := s.fs.Restore(doc.ID, doc.Name, result.TargetDir, result.StoredName); err != nil {
					return err
				}
				doc.Status = "inbox"
				doc.UpdatedAt = now
				result.Status = model.ItemRolledBack
				result.StoredName = ""
				result.UpdatedAt = now
			case model.ItemSkipped, model.ItemFailed, model.ItemPending:
				// Never moved: nothing to restore, but record the rollback.
				result.Status = model.ItemRolledBack
				result.StoredName = ""
				result.UpdatedAt = now
			}
		}

		batch.Status = model.BatchRolledBack
		batch.UpdatedAt = now
		finished := now
		batch.FinishedAt = &finished
		summary = batch
		return nil
	})
	if err != nil {
		return nil, err
	}
	return summary, nil
}

func batchNumber(seq int) string {
	return fmt.Sprintf("BATCH-%06d", seq)
}

func hasStatus(results []model.ItemResult, status string) bool {
	for _, result := range results {
		if result.Status == status {
			return true
		}
	}
	return false
}

func hasIssue(issues []string, issue string) bool {
	for _, value := range issues {
		if value == issue {
			return true
		}
	}
	return false
}

// hasArchivedDuplicate reports whether another document with identical
// content has already been moved to the archive.
func hasArchivedDuplicate(state *model.State, doc *model.Document) bool {
	for _, other := range state.Documents {
		if other.ID == doc.ID || other.Status != "archived" {
			continue
		}
		if other.Hash == doc.Hash {
			return true
		}
	}
	return false
}

func appendUnique(items []string, value string) []string {
	if hasIssue(items, value) {
		return items
	}
	return append(items, value)
}
