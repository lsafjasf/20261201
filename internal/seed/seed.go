package seed

import (
	"time"

	"policy-diff/internal/diff"
	"policy-diff/internal/store"
)

const (
	oldDocID = "sample_policy_2023"
	newDocID = "sample_policy_2025"
)

// SeedIfEmpty 在数据目录为空时写入两份示例制度文本。
func SeedIfEmpty(storage *store.Store, oldTitle, oldContent, newTitle, newContent string) error {
	docs, err := storage.ListDocuments()
	if err != nil {
		return err
	}
	if len(docs) > 0 {
		return nil
	}

	now := time.Now()
	oldDoc := &store.Document{
		ID:        oldDocID,
		Title:     oldTitle,
		Source:    "sample",
		Content:   oldContent,
		CreatedAt: now.Add(-time.Minute),
	}
	oldDoc.Preamble, oldDoc.Clauses = diff.SplitClauses(oldContent)
	newDoc := &store.Document{
		ID:        newDocID,
		Title:     newTitle,
		Source:    "sample",
		Content:   newContent,
		CreatedAt: now,
	}
	newDoc.Preamble, newDoc.Clauses = diff.SplitClauses(newContent)
	if err := storage.SaveDocument(oldDoc); err != nil {
		return err
	}
	return storage.SaveDocument(newDoc)
}
