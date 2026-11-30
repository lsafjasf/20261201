package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var ErrNotFound = errors.New("记录不存在")

// Store 基于单个 JSON 文件实现，内存读写、变更后整体落盘。
type Store struct {
	mu   sync.RWMutex
	path string
	db   DB
}

func Open(path string) (*Store, error) {
	s := &Store{path: path}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(raw, &s.db); err != nil {
		return nil, fmt.Errorf("解析数据文件 %s: %w", path, err)
	}
	return s, nil
}

func (s *Store) persistLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s.db, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) ListTickets() []*Ticket {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Ticket, len(s.db.Tickets))
	copy(out, s.db.Tickets)
	return out
}

func (s *Store) GetTicket(id string) (*Ticket, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, t := range s.db.Tickets {
		if t.ID == id {
			cp := *t
			return &cp, true
		}
	}
	return nil, false
}

func (s *Store) nextIDLocked(prefix string, seq *int) string {
	*seq++
	return fmt.Sprintf("%s%04d", prefix, *seq)
}

// CreateHandover 生成编号并落盘一条新的交接记录。
func (s *Store) CreateHandover(h *Handover) (*Handover, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h.ID = s.nextIDLocked("HO-", &s.db.SeqHand)
	s.db.Handovers = append(s.db.Handovers, h)
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	cp := *h
	return &cp, nil
}

// HandoverFilter 描述交接记录的筛选条件，空值表示不限制。
type HandoverFilter struct {
	Status   string
	TicketID string
	ToAgent  string
	Keyword  string
}

func (s *Store) ListHandovers(f HandoverFilter) []*Handover {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Handover, 0, len(s.db.Handovers))
	for _, h := range s.db.Handovers {
		if f.Status != "" && !strings.EqualFold(h.Status, f.Status) {
			continue
		}
		if f.TicketID != "" && !strings.EqualFold(h.TicketID, f.TicketID) {
			continue
		}
		if f.ToAgent != "" && !strings.EqualFold(h.ToAgent, f.ToAgent) {
			continue
		}
		if f.Keyword != "" && !handoverContains(h, strings.ToLower(f.Keyword)) {
			continue
		}
		cp := *h
		out = append(out, &cp)
	}
	return out
}

func handoverContains(h *Handover, kw string) bool {
	hay := []string{h.ID, h.TicketID, h.TicketSubject, h.Customer,
		h.FromAgent, h.ToAgent, h.Reason, h.Draft.Summary}
	hay = append(hay, h.Draft.Risks...)
	hay = append(hay, h.Draft.Commitments...)
	hay = append(hay, h.Draft.NextActions...)
	for _, item := range hay {
		if strings.Contains(strings.ToLower(item), kw) {
			return true
		}
	}
	return false
}

func (s *Store) GetHandover(id string) (*Handover, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, h := range s.db.Handovers {
		if h.ID == id {
			cp := *h
			return &cp, true
		}
	}
	return nil, false
}

// UpdateHandover 在锁内执行变更并落盘，mutate 返回错误时不写入。
func (s *Store) UpdateHandover(id string, mutate func(*Handover) error) (*Handover, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, h := range s.db.Handovers {
		if h.ID != id {
			continue
		}
		if err := mutate(h); err != nil {
			return nil, err
		}
		if err := s.persistLocked(); err != nil {
			return nil, err
		}
		cp := *h
		return &cp, nil
	}
	return nil, ErrNotFound
}

func (s *Store) Agents() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	seen := map[string]bool{}
	var out []string
	for _, h := range s.db.Handovers {
		for _, name := range []string{h.FromAgent, h.ToAgent} {
			if name != "" && !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	return out
}
