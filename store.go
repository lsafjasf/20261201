package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

var (
	errNotFound = errors.New("资源不存在")
	errConflict = errors.New("当前版本已变化")
	errInvalid  = errors.New("请求数据无效")
)

type FileStore struct {
	root string
	mu   sync.Mutex
}

func NewFileStore(root string) (*FileStore, error) {
	store := &FileStore{root: root}
	if err := os.MkdirAll(filepath.Join(root, "tables"), 0o755); err != nil {
		return nil, fmt.Errorf("创建表格目录: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "plans"), 0o755); err != nil {
		return nil, fmt.Errorf("创建计划目录: %w", err)
	}
	if err := store.seedDemo(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *FileStore) seedDemo() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tables, err := s.loadAllUnlocked()
	if err != nil {
		return err
	}
	if len(tables) > 0 {
		return nil
	}
	snapshot, err := ParseCSV(strings.NewReader(demoCSV))
	if err != nil {
		return fmt.Errorf("初始化示例表格: %w", err)
	}
	_, err = s.createUnlocked("2026 年销售明细", snapshot)
	return err
}

func (s *FileStore) CreateTable(name string, snapshot Snapshot) (TableView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.createUnlocked(name, snapshot)
}

func (s *FileStore) createUnlocked(name string, snapshot Snapshot) (TableView, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "未命名表格"
	}
	if utf8.RuneCountInString(name) > 120 {
		return TableView{}, fmt.Errorf("%w: 表格名称不能超过 120 个字符", errInvalid)
	}
	now := nowRFC3339()
	document := &TableDocument{
		ID:             randomID(),
		Name:           name,
		CreatedAt:      now,
		UpdatedAt:      now,
		CurrentVersion: 1,
		Versions: []TableVersion{{
			Version:   1,
			CreatedAt: now,
			Label:     "导入 CSV",
			Snapshot:  snapshot.Clone(),
		}},
	}
	if err := s.saveTableUnlocked(document); err != nil {
		return TableView{}, err
	}
	return NewTableView(document), nil
}

func (s *FileStore) ListTables() ([]TableSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	documents, err := s.loadAllUnlocked()
	if err != nil {
		return nil, err
	}
	out := make([]TableSummary, 0, len(documents))
	for _, document := range documents {
		current := document.Current()
		out = append(out, TableSummary{
			ID:          document.ID,
			Name:        document.Name,
			Version:     document.CurrentVersion,
			RowCount:    len(current.Rows),
			ColumnCount: len(current.Columns),
			UpdatedAt:   document.UpdatedAt,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].UpdatedAt > out[j].UpdatedAt
	})
	return out, nil
}

func (s *FileStore) GetTable(id string) (TableView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	document, err := s.loadTableUnlocked(id)
	if err != nil {
		return TableView{}, err
	}
	return NewTableView(document), nil
}

func (s *FileStore) SavePlan(tableID string, baseVersion int, plan *OperationPlan, prompt string) (PendingPlan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	document, err := s.loadTableUnlocked(tableID)
	if err != nil {
		return PendingPlan{}, err
	}
	if document.CurrentVersion != baseVersion {
		return PendingPlan{}, fmt.Errorf("%w: 表格版本已变化，请重新生成计划", errConflict)
	}
	pending := PendingPlan{
		ID:          randomID(),
		TableID:     tableID,
		BaseVersion: baseVersion,
		CreatedAt:   nowRFC3339(),
		Prompt:      prompt,
		Plan:        plan,
	}
	path := filepath.Join(s.root, "plans", pending.ID+".json")
	if err := writeJSONFile(path, pending); err != nil {
		return PendingPlan{}, fmt.Errorf("保存计划: %w", err)
	}
	return pending, nil
}

func (s *FileStore) loadTableUnlocked(id string) (*TableDocument, error) {
	if !validID(id) {
		return nil, errNotFound
	}
	path := filepath.Join(s.root, "tables", id+".json")
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("读取表格: %w", err)
	}
	var document TableDocument
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil, fmt.Errorf("解析表格 JSON: %w", err)
	}
	if document.ID != id || document.CurrentVersion < 1 ||
		document.CurrentVersion > len(document.Versions) {
		return nil, fmt.Errorf("表格 JSON 数据损坏: %s", id)
	}
	return &document, nil
}

func (s *FileStore) loadPlanUnlocked(id string) (*PendingPlan, error) {
	if !validID(id) {
		return nil, errNotFound
	}
	raw, err := os.ReadFile(filepath.Join(s.root, "plans", id+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("读取计划: %w", err)
	}
	var pending PendingPlan
	if err := json.Unmarshal(raw, &pending); err != nil {
		return nil, fmt.Errorf("解析计划 JSON: %w", err)
	}
	if pending.ID != id || pending.Plan == nil {
		return nil, fmt.Errorf("计划 JSON 数据损坏: %s", id)
	}
	return &pending, nil
}

func (s *FileStore) loadAllUnlocked() ([]*TableDocument, error) {
	entries, err := os.ReadDir(filepath.Join(s.root, "tables"))
	if err != nil {
		return nil, fmt.Errorf("读取表格目录: %w", err)
	}
	out := make([]*TableDocument, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		document, err := s.loadTableUnlocked(id)
		if err != nil {
			return nil, err
		}
		out = append(out, document)
	}
	return out, nil
}

func (s *FileStore) saveTableUnlocked(document *TableDocument) error {
	path := filepath.Join(s.root, "tables", document.ID+".json")
	if err := writeJSONFile(path, document); err != nil {
		return fmt.Errorf("保存表格: %w", err)
	}
	return nil
}

func writeJSONFile(path string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*.json")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(raw); err != nil {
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
	return os.Rename(tempName, path)
}

func validID(id string) bool {
	if len(id) != 16 {
		return false
	}
	for _, char := range id {
		if (char < '0' || char > '9') && (char < 'a' || char > 'f') {
			return false
		}
	}
	return true
}

const demoCSV = `部门,员工,销售额,日期
华东,张三,12800.50,2026-01-03
华南,王五,15200,2026-01-04
华北,钱七,9900,2026-01-05
华东,李四,8600,2026-01-06
华南,赵六,7400,2026-01-07
华北,孙八,6100,2026-01-08
华东,周九,4300,2026-01-09
华南,吴十,5100,2026-01-10`
