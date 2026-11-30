package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Store 以单个 JSON 文件持久化全部数据，写操作加锁并整体落盘。
type Store struct {
	mu   sync.Mutex
	path string
	data Data
}

type Data struct {
	Opportunities []Opportunity `json:"opportunities"`
	Signals       []Signal      `json:"signals"`
	Dispositions  []Disposition `json:"dispositions"`
	Seq           int           `json:"seq"`
}

func OpenStore(path string) (*Store, error) {
	s := &Store{path: path}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.data = seedData()
		return s, s.saveLocked()
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &s.data); err != nil {
		return nil, fmt.Errorf("解析数据文件失败: %w", err)
	}
	return s, nil
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) nextIDLocked(prefix string) string {
	s.data.Seq++
	return fmt.Sprintf("%s-%04d", prefix, s.data.Seq)
}

var ErrNotFound = errors.New("记录不存在")

func (s *Store) snapshot() Data {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data
}

func (s *Store) findOppLocked(id string) (*Opportunity, error) {
	for i := range s.data.Opportunities {
		if s.data.Opportunities[i].ID == id {
			return &s.data.Opportunities[i], nil
		}
	}
	return nil, ErrNotFound
}

// AddSignal 追加一条经 mock 模型评分后的信号并落盘。
func (s *Store) AddSignal(sig Signal) (Signal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.findOppLocked(sig.OppID); err != nil {
		return Signal{}, err
	}
	sig.ID = s.nextIDLocked("sig")
	if sig.OccurredAt.IsZero() {
		sig.OccurredAt = time.Now()
	}
	sig.Status = SigActive
	v := MockModel{}.Evaluate(&sig)
	sig.Level, sig.Confidence, sig.Reason = v.Level, v.Confidence, v.Reason
	s.data.Signals = append(s.data.Signals, sig)
	return sig, s.saveLocked()
}

// ChangeStage 变更商机阶段；发生回退时自动生成阶段回退信号。
func (s *Store) ChangeStage(oppID, to string) (Opportunity, *Signal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	opp, err := s.findOppLocked(oppID)
	if err != nil {
		return Opportunity{}, nil, err
	}
	if stageIndex(to) < 0 {
		return Opportunity{}, nil, fmt.Errorf("未知阶段: %s", to)
	}
	from := opp.Stage
	if from == to {
		return *opp, nil, nil
	}
	opp.Stage = to
	opp.StageHistory = append(opp.StageHistory, StageChange{From: from, To: to, At: time.Now()})

	var regressed *Signal
	if diff := stageIndex(from) - stageIndex(to); diff > 0 && to != "赢单" {
		sig := Signal{
			ID:         s.nextIDLocked("sig"),
			OppID:      oppID,
			Type:       SigStageRegress,
			OccurredAt: time.Now(),
			Summary:    fmt.Sprintf("阶段从「%s」回退到「%s」", from, to),
			Count:      diff,
			Status:     SigActive,
		}
		v := MockModel{}.Evaluate(&sig)
		sig.Level, sig.Confidence, sig.Reason = v.Level, v.Confidence, v.Reason
		s.data.Signals = append(s.data.Signals, sig)
		regressed = &s.data.Signals[len(s.data.Signals)-1]
	}
	return *opp, regressed, s.saveLocked()
}

// AddDisposition 记录销售对信号的确认/处置，并更新信号状态。
func (s *Store) AddDisposition(signalID, action, note, by string) (Disposition, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var target *Signal
	for i := range s.data.Signals {
		if s.data.Signals[i].ID == signalID {
			target = &s.data.Signals[i]
			break
		}
	}
	if target == nil {
		return Disposition{}, ErrNotFound
	}
	switch action {
	case "confirm":
		target.Status = SigConfirmed
	case "dispose":
		target.Status = SigDisposed
	case "dismiss":
		target.Status = SigDismissed
	default:
		return Disposition{}, fmt.Errorf("未知处置动作: %s", action)
	}
	d := Disposition{
		ID:       s.nextIDLocked("dis"),
		SignalID: signalID,
		OppID:    target.OppID,
		Action:   action,
		Note:     note,
		By:       by,
		At:       time.Now(),
	}
	s.data.Dispositions = append(s.data.Dispositions, d)
	return d, s.saveLocked()
}
