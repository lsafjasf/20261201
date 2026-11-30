package contentreview

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type FileStore struct {
	path string
}

func NewFileStore(path string) *FileStore {
	return &FileStore{path: path}
}

func (s *FileStore) Load() (State, error) {
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return State{}, nil
	}
	if err != nil {
		return State{}, fmt.Errorf("读取状态文件: %w", err)
	}
	var state State
	if err := json.Unmarshal(raw, &state); err != nil {
		return State{}, fmt.Errorf("解析状态文件: %w", err)
	}
	if state.Articles == nil {
		state.Articles = []Article{}
	}
	if state.Runs == nil {
		state.Runs = []ReviewRun{}
	}
	if state.Audits == nil {
		state.Audits = []AuditEntry{}
	}
	return state, nil
}

func (s *FileStore) Save(state State) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("创建状态目录: %w", err)
	}
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化状态: %w", err)
	}
	raw = append(raw, '\n')
	temp, err := os.CreateTemp(filepath.Dir(s.path), ".state-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时状态文件: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(raw); err != nil {
		temp.Close()
		return fmt.Errorf("写入临时状态文件: %w", err)
	}
	if err := temp.Chmod(0o644); err != nil {
		temp.Close()
		return fmt.Errorf("设置状态文件权限: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("关闭临时状态文件: %w", err)
	}
	if err := os.Rename(tempName, s.path); err != nil {
		return fmt.Errorf("替换状态文件: %w", err)
	}
	return nil
}

func loadSeedArticles(path string) ([]Article, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取示例文章: %w", err)
	}
	var seeds []Article
	if err := json.Unmarshal(raw, &seeds); err != nil {
		return nil, fmt.Errorf("解析示例文章: %w", err)
	}
	return seeds, nil
}
