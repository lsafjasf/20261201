package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Fact 是一条需要被保护的事实(数字、价格、日期等)。
type Fact struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Value string `json:"value"`
}

// Script 是一份话术及其受保护的事实、承诺边界与渠道规则。
type Script struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Channel      string   `json:"channel"` // email | phone | sms
	Salutation   string   `json:"salutation"`
	RequiredInfo []string `json:"requiredInfo"`
	Facts        []Fact   `json:"facts"`
	Commitments  []string `json:"commitments"` // 允许出现的承诺边界
	CreatedAt    string   `json:"createdAt"`
}

// ChannelCheck 记录单条渠道校验结果。
type ChannelCheck struct {
	Rule   string `json:"rule"`
	Pass   bool   `json:"pass"`
	Detail string `json:"detail"`
}

// FactAlert 标记共享事实变化影响到的版本。
type FactAlert struct {
	FactID   string `json:"factId"`
	Label    string `json:"label"`
	OldValue string `json:"oldValue"`
	NewValue string `json:"newValue"`
	At       string `json:"at"`
}

// Version 是话术的一个不可变版本;人工修改会产生新分支版本。
type Version struct {
	ID                string         `json:"id"`
	ScriptID          string         `json:"scriptId"`
	ParentID          string         `json:"parentId"` // 空表示原始版本
	Branch            string         `json:"branch"`
	Source            string         `json:"source"` // original | generated | human
	Text              string         `json:"text"`
	Note              string         `json:"note"`
	AddedCommitments  []string       `json:"addedCommitments"`  // 相对父版本新增的承诺
	OmittedFacts      []string       `json:"omittedFacts"`      // 相对父版本遗漏的事实
	Checks            []ChannelCheck `json:"checks"`            // 渠道校验结果
	FactAlerts        []FactAlert    `json:"factAlerts"`        // 共享事实变化标记
	CreatedAt         string         `json:"createdAt"`
}

type store struct {
	mu       sync.Mutex
	dir      string
	Scripts  map[string]*Script  `json:"scripts"`
	Versions map[string]*Version `json:"versions"`
	seq      int
}

func newStore(dir string) (*store, error) {
	s := &store{
		dir:      dir,
		Scripts:  map[string]*Script{},
		Versions: map[string]*Version{},
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	for _, name := range []string{"scripts.json", "versions.json"} {
		if _, err := os.Stat(filepath.Join(dir, name)); errors.Is(err, os.ErrNotExist) {
			if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0o644); err != nil {
				return nil, err
			}
		}
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *store) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := readJSON(filepath.Join(s.dir, "scripts.json"), &s.Scripts); err != nil {
		return err
	}
	return readJSON(filepath.Join(s.dir, "versions.json"), &s.Versions)
}

func (s *store) saveLocked() error {
	if err := writeJSON(filepath.Join(s.dir, "scripts.json"), s.Scripts); err != nil {
		return err
	}
	return writeJSON(filepath.Join(s.dir, "versions.json"), s.Versions)
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, v)
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *store) nextIDLocked(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixNano()/1e6, s.seq)
}

func nowISO() string { return time.Now().Format(time.RFC3339) }

func (s *store) versionsOfLocked(scriptID string) []*Version {
	var out []*Version
	for _, v := range s.Versions {
		if v.ScriptID == scriptID {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt < out[j].CreatedAt })
	return out
}
