package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

//go:embed data/seed.json
var seedFiles embed.FS

type App struct {
	mu        sync.Mutex
	storePath string
	store     Store
}

func newApp(storePath string) (*App, error) {
	app := &App{storePath: storePath}
	if err := app.load(); err != nil {
		return nil, err
	}
	return app, nil
}

func (a *App) load() error {
	raw, err := os.ReadFile(a.storePath)
	if errors.Is(err, os.ErrNotExist) {
		raw, err = seedFiles.ReadFile("data/seed.json")
	}
	if err != nil {
		return fmt.Errorf("read store: %w", err)
	}
	if err := json.Unmarshal(raw, &a.store); err != nil {
		return fmt.Errorf("decode store: %w", err)
	}
	if a.store.SchemaVersion == 0 {
		a.store.SchemaVersion = 1
	}
	if len(a.store.Documents) == 0 {
		return errors.New("store has no documents")
	}
	for _, doc := range a.store.Documents {
		if _, ok := documentVersion(doc, doc.CurrentVersionID); !ok {
			return fmt.Errorf("document %s has invalid current version", doc.ID)
		}
	}
	if _, err := os.Stat(a.storePath); errors.Is(err, os.ErrNotExist) {
		return a.persistLocked()
	}
	return nil
}

func (a *App) persistLocked() error {
	raw, err := json.MarshalIndent(a.store, "", "  ")
	if err != nil {
		return fmt.Errorf("encode store: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(a.storePath), 0o755); err != nil {
		return fmt.Errorf("create store directory: %w", err)
	}
	temp := a.storePath + ".tmp"
	if err := os.WriteFile(temp, append(raw, '\n'), 0o644); err != nil {
		return fmt.Errorf("write temporary store: %w", err)
	}
	if err := os.Rename(temp, a.storePath); err != nil {
		return fmt.Errorf("replace store: %w", err)
	}
	return nil
}

func (a *App) document(id string) (*Document, bool) {
	for _, doc := range a.store.Documents {
		if doc.ID == id {
			return doc, true
		}
	}
	return nil, false
}

func documentVersion(doc *Document, id string) (*Version, bool) {
	for _, version := range doc.Versions {
		if version.ID == id {
			return version, true
		}
	}
	return nil, false
}

func cloneDocument(doc *Document) *Document {
	copy := *doc
	copy.Glossary = append([]string(nil), doc.Glossary...)
	copy.Versions = make([]*Version, 0, len(doc.Versions))
	for _, version := range doc.Versions {
		versionCopy := *version
		versionCopy.Sentences = cloneSentences(version.Sentences)
		copy.Versions = append(copy.Versions, &versionCopy)
	}
	return &copy
}

func cloneSentences(sentences []Sentence) []Sentence {
	out := make([]Sentence, 0, len(sentences))
	for _, sentence := range sentences {
		sentence.SourceRefs = append([]string(nil), sentence.SourceRefs...)
		out = append(out, sentence)
	}
	return out
}
