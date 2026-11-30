package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Store 以 JSON 文件持久化全部数据，内存缓存加互斥锁保护。
type Store struct {
	mu         sync.RWMutex
	dir        string
	RuleSets   []RuleSet   `json:"ruleSets"`
	Articles   []Article   `json:"articles"`
	Exceptions []Exception `json:"exceptions"`
	seq        int
}

func OpenStore(dir string) (*Store, error) {
	s := &Store{dir: dir}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	path := s.path()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, s); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return s, nil
}

func (s *Store) path() string { return filepath.Join(s.dir, "store.json") }

// save 调用方须已持有写锁。
func (s *Store) save() error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path())
}

func (s *Store) nextID(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s-%06d", prefix, s.seq)
}

func (s *Store) findRuleSet(id string) (*RuleSet, error) {
	for i := range s.RuleSets {
		if s.RuleSets[i].ID == id {
			return &s.RuleSets[i], nil
		}
	}
	return nil, fmt.Errorf("ruleset %q not found", id)
}

func (s *Store) findArticle(id string) (*Article, error) {
	for i := range s.Articles {
		if s.Articles[i].ID == id {
			return &s.Articles[i], nil
		}
	}
	return nil, fmt.Errorf("article %q not found", id)
}

func (s *Store) findException(id string) (*Exception, error) {
	for i := range s.Exceptions {
		if s.Exceptions[i].ID == id {
			return &s.Exceptions[i], nil
		}
	}
	return nil, fmt.Errorf("exception %q not found", id)
}

// selectRuleSet 按渠道/受众/文章类型选择匹配度最高的规范。
func (s *Store) selectRuleSet(channel, audience, articleType string) (*RuleSet, error) {
	best, bestScore := -1, 0
	score := func(list []string, v string) (int, bool) {
		if len(list) == 0 {
			return 1, true // 通配
		}
		for _, x := range list {
			if x == v {
				return 2, true
			}
		}
		return 0, false
	}
	for i := range s.RuleSets {
		rs := &s.RuleSets[i]
		total := 0
		ok := true
		for _, sc := range []struct {
			list []string
			v    string
		}{{rs.Channels, channel}, {rs.Audiences, audience}, {rs.ArticleTypes, articleType}} {
			if sc.v == "" {
				continue
			}
			n, matched := score(sc.list, sc.v)
			if !matched {
				ok = false
				break
			}
			total += n
		}
		if ok && total > bestScore {
			best, bestScore = i, total
		}
	}
	if best < 0 {
		return nil, errors.New("no matching ruleset")
	}
	return &s.RuleSets[best], nil
}

// approvedExceptions 返回某规范下已批准的例外。
func (s *Store) approvedExceptions(ruleSetID string) []Exception {
	var out []Exception
	for _, e := range s.Exceptions {
		if e.RuleSetID == ruleSetID && e.Status == "approved" {
			out = append(out, e)
		}
	}
	return out
}
