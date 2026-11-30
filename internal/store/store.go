// Package store 用 JSON 文件持久化聚合根，flock 保证跨进程并发安全。
package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"syscall"

	"resumereview/internal/model"
)

var ErrNotFound = errors.New("候选人不存在")

type Store struct {
	dir string
}

func New(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "candidates"), 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dir, "locks"), 0o755); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

// NewID 生成随机十六进制 ID。
func NewID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func (s *Store) candidatePath(id string) string {
	return filepath.Join(s.dir, "candidates", id+".json")
}

func (s *Store) lockPath(id string) string {
	return filepath.Join(s.dir, "locks", id+".lock")
}

// lockFile 对指定候选人加锁，返回的关闭函数负责释放。
func (s *Store) lockFile(id string, exclusive bool) (func(), error) {
	path := s.lockPath(id)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	how := syscall.LOCK_SH
	if exclusive {
		how = syscall.LOCK_EX
	}
	if err := syscall.Flock(int(f.Fd()), how); err != nil {
		f.Close()
		return nil, err
	}
	return func() {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}, nil
}

func readFile(path string) (*model.Candidate, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	var c model.Candidate
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("读取候选人数据损坏: %w", err)
	}
	return &c, nil
}

func atomicWrite(path string, c *model.Candidate) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Get 在共享锁下读取一个候选人。
func (s *Store) Get(id string) (*model.Candidate, error) {
	unlock, err := s.lockFile(id, false)
	if err != nil {
		return nil, err
	}
	defer unlock()
	return readFile(s.candidatePath(id))
}

// Create 在排他锁下创建候选人，文件已存在则返回错误。
func (s *Store) Create(c *model.Candidate) error {
	unlock, err := s.lockFile(c.ID, true)
	if err != nil {
		return err
	}
	defer unlock()
	if _, err := os.Stat(s.candidatePath(c.ID)); err == nil {
		return fmt.Errorf("候选人 %s 已存在", c.ID)
	}
	return atomicWrite(s.candidatePath(c.ID), c)
}

// Update 在排他锁下读取-修改-原子写回，fn 返回错误则不写回。
func (s *Store) Update(id string, fn func(*model.Candidate) error) (*model.Candidate, error) {
	unlock, err := s.lockFile(id, true)
	if err != nil {
		return nil, err
	}
	defer unlock()

	c, err := readFile(s.candidatePath(id))
	if err != nil {
		return nil, err
	}
	if err := fn(c); err != nil {
		return nil, err
	}
	if err := atomicWrite(s.candidatePath(id), c); err != nil {
		return nil, err
	}
	return c, nil
}

// List 读取全部候选人，按创建时间之外的 ID 排序保证输出稳定。
func (s *Store) List() ([]*model.Candidate, error) {
	entries, err := os.ReadDir(filepath.Join(s.dir, "candidates"))
	if err != nil {
		return nil, err
	}
	var out []*model.Candidate
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		id := e.Name()[:len(e.Name())-len(".json")]
		c, err := s.Get(id)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt < out[j].CreatedAt })
	return out, nil
}
