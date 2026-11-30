package inspection

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// ErrNotFound 表示按 clientId 查找不到记录。
var ErrNotFound = errors.New("record not found")

// Store 用单个 JSON 文件保存全部巡检记录，支持并发访问。
type Store struct {
	mu    sync.RWMutex
	path  string
	state State
}

// NewStore 打开（或创建）path 指向的 JSON 状态文件。
func NewStore(path string) (*Store, error) {
	s := &Store{path: path, state: State{NextID: 1, Records: []Record{}}}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s, s.persistLocked()
		}
		return nil, err
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &s.state); err != nil {
			return nil, err
		}
	}
	if s.state.Records == nil {
		s.state.Records = []Record{}
	}
	if s.state.NextID == 0 {
		s.state.NextID = 1
	}
	return s, nil
}

// Submit 幂等写入一条记录；相同 clientId 重复提交时返回既有记录。
func (s *Store) Submit(req SubmitRequest) (Record, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if existing, ok := s.findByClientIDLocked(req.ClientID); ok {
		return existing, true, nil
	}

	rec := Record{
		ClientID:    req.ClientID,
		Checkpoint:  req.Checkpoint,
		Result:      req.Result,
		Note:        req.Note,
		Photos:      req.Photos,
		CreatedAt:   req.CreatedAt,
		SubmittedAt: time.Now().UTC().Format(time.RFC3339),
		ServerID:    s.state.NextID,
	}
	s.state.NextID++
	s.state.Records = append(s.state.Records, rec)
	if err := s.persistLocked(); err != nil {
		return Record{}, false, err
	}
	return rec, false, nil
}

// List 返回全部已提交记录的副本，按服务端 ID 升序。
func (s *Store) List() []Record {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Record, len(s.state.Records))
	copy(out, s.state.Records)
	return out
}

// FindByClientID 按幂等键查找记录。
func (s *Store) FindByClientID(clientID string) (Record, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.findByClientIDLocked(clientID)
	if !ok {
		return Record{}, ErrNotFound
	}
	return rec, nil
}

func (s *Store) findByClientIDLocked(clientID string) (Record, bool) {
	for _, rec := range s.state.Records {
		if rec.ClientID == clientID {
			return rec, true
		}
	}
	return Record{}, false
}

// persistLocked 通过临时文件 + rename 实现原子写入，调用方需持有写锁。
func (s *Store) persistLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(&s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
