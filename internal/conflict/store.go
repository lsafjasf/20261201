package conflict

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type documentFile struct {
	SchemaVersion int        `json:"schemaVersion"`
	Documents     []Document `json:"documents"`
}

type conflictFile struct {
	SchemaVersion int        `json:"schemaVersion"`
	Conflicts     []Conflict `json:"conflicts"`
}

type Store struct {
	dir string
}

func NewStore(dir string) *Store {
	return &Store{dir: dir}
}

func (s *Store) LoadOrSeed(now func() time.Time) (*Database, error) {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}

	documentsPath := filepath.Join(s.dir, "documents.json")
	conflictsPath := filepath.Join(s.dir, "conflicts.json")
	_, documentsErr := os.Stat(documentsPath)
	_, conflictsErr := os.Stat(conflictsPath)

	documentsMissing := errors.Is(documentsErr, os.ErrNotExist)
	conflictsMissing := errors.Is(conflictsErr, os.ErrNotExist)
	if documentsMissing && conflictsMissing {
		db := Seed(now())
		if err := s.Save(db); err != nil {
			return nil, err
		}
		return db, nil
	}
	if documentsMissing != conflictsMissing {
		return nil, errors.New("incomplete data directory: documents.json and conflicts.json must both exist")
	}
	if documentsErr != nil {
		return nil, fmt.Errorf("stat documents file: %w", documentsErr)
	}
	if conflictsErr != nil {
		return nil, fmt.Errorf("stat conflicts file: %w", conflictsErr)
	}

	db, err := s.readDocuments(documentsPath)
	if err != nil {
		return nil, err
	}
	conflictState, err := s.readConflicts(conflictsPath)
	if err != nil {
		return nil, err
	}
	db.Conflicts = conflictState.Conflicts
	if db.SchemaVersion == 0 {
		db.SchemaVersion = 1
	}
	return db, nil
}

func (s *Store) Save(db *Database) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	documents := documentFile{SchemaVersion: db.SchemaVersion, Documents: db.Documents}
	conflicts := conflictFile{SchemaVersion: db.SchemaVersion, Conflicts: db.Conflicts}
	if err := writeJSONAtomic(filepath.Join(s.dir, "documents.json"), documents); err != nil {
		return fmt.Errorf("write documents: %w", err)
	}
	if err := writeJSONAtomic(filepath.Join(s.dir, "conflicts.json"), conflicts); err != nil {
		return fmt.Errorf("write conflicts: %w", err)
	}
	return nil
}

func (s *Store) readDocuments(path string) (*Database, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read documents: %w", err)
	}
	var file documentFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("decode documents: %w", err)
	}
	return &Database{SchemaVersion: file.SchemaVersion, Documents: file.Documents}, nil
}

func (s *Store) readConflicts(path string) (*Database, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read conflicts: %w", err)
	}
	var file conflictFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("decode conflicts: %w", err)
	}
	return &Database{SchemaVersion: file.SchemaVersion, Conflicts: file.Conflicts}, nil
}

func writeJSONAtomic(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	temp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*.tmp")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempName, path); err != nil {
		return err
	}
	return nil
}
