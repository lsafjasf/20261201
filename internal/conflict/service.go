package conflict

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrNotFound      = errors.New("conflict not found")
	ErrInvalidAction = errors.New("invalid action")
	ErrInvalidInput  = errors.New("invalid input")
)

type Service struct {
	mu        sync.Mutex
	store     *Store
	matcher   MockModel
	clock     func() time.Time
	state     *Database
	checkedAt string
}

func NewService(dataDir string, clock func() time.Time) (*Service, error) {
	if clock == nil {
		clock = time.Now
	}
	store := NewStore(dataDir)
	state, err := store.LoadOrSeed(clock)
	if err != nil {
		return nil, err
	}
	return &Service{
		store: store, clock: clock, state: state,
		checkedAt: nowRFC3339(clock()),
	}, nil
}

func (s *Service) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()

	conflicts := cloneConflicts(s.state.Conflicts)
	sort.SliceStable(conflicts, func(i, j int) bool {
		leftRank, rightRank := statusSortRank(conflicts[i].Status), statusSortRank(conflicts[j].Status)
		if leftRank != rightRank {
			return leftRank < rightRank
		}
		if conflicts[i].QueuePriority != conflicts[j].QueuePriority {
			return conflicts[i].QueuePriority > conflicts[j].QueuePriority
		}
		return conflicts[i].UpdatedAt > conflicts[j].UpdatedAt
	})

	documents := cloneDocuments(s.state.Documents)
	sort.SliceStable(documents, func(i, j int) bool {
		return documents[i].UpdatedAt > documents[j].UpdatedAt
	})

	return Snapshot{
		Model: ModelInfo{
			Name: "本地主题对照 Mock", Mode: "local-mock", Version: "1.0.0",
			CheckedAt: s.checkedAt,
		},
		Stats:          buildStats(documents, conflicts),
		Conflicts:      conflicts,
		Documents:      documents,
		Activity:       buildActivity(conflicts, 8),
		AuthorityScale: authorityLevels,
		QueueBasis:     "队列按“待复核优先 → 最高来源权威度 → 最近更新时间”排列，仅决定查看顺序。",
		Disclaimer:     "系统只做主题配对并保留双方证据，不判断哪份资料正确，也不自动修改结论。",
	}
}

func (s *Service) Action(conflictID string, request ActionRequest) (Conflict, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	status, label, ok := actionStatus(request.Action)
	if !ok {
		return Conflict{}, ErrInvalidAction
	}
	conflict, err := s.findConflict(conflictID)
	if err != nil {
		return Conflict{}, err
	}

	now := s.clock().UTC()
	actor := strings.TrimSpace(request.Actor)
	if actor == "" {
		actor = "资料治理员"
	}
	note := strings.TrimSpace(request.Note)
	if len([]rune(note)) > 500 {
		return Conflict{}, fmt.Errorf("%w: 处理说明不能超过 500 字", ErrInvalidInput)
	}

	oldStatus := conflict.Status
	conflict.Status = status
	conflict.UpdatedAt = nowRFC3339(now)
	conflict.History = append(conflict.History, HistoryEvent{
		ID: newID("ev", now), At: nowRFC3339(now), Actor: actor, Action: request.Action,
		Label: label, Detail: "人工处理已写入冲突记录。", Note: note,
		FromStatus: oldStatus, ToStatus: status,
	})

	if err := s.store.Save(s.state); err != nil {
		return Conflict{}, err
	}
	return cloneConflict(*conflict), nil
}

func (s *Service) UpdateDocument(documentID string, request DocumentUpdateRequest) (DocumentUpdateResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	document, err := s.findDocument(documentID)
	if err != nil {
		return DocumentUpdateResult{}, err
	}
	request.Topic = strings.TrimSpace(request.Topic)
	request.Text = strings.TrimSpace(request.Text)
	request.Source = strings.TrimSpace(request.Source)
	if request.Topic == "" || request.Text == "" {
		return DocumentUpdateResult{}, fmt.Errorf("%w: 主题和原文不能为空", ErrInvalidInput)
	}
	if request.Authority < 1 || request.Authority > 5 {
		return DocumentUpdateResult{}, fmt.Errorf("%w: 权威度必须在 1 到 5 之间", ErrInvalidInput)
	}
	if len([]rune(request.Text)) > 1200 || len([]rune(request.Topic)) > 80 {
		return DocumentUpdateResult{}, fmt.Errorf("%w: 原文或主题过长", ErrInvalidInput)
	}

	now := s.clock().UTC()
	nextVersion := document.CurrentVersion + 1
	if request.Source == "" {
		request.Source = document.Source
	}
	document.Versions = append(document.Versions, DocumentVersion{
		Number: nextVersion, Topic: request.Topic, Text: request.Text,
		UpdatedAt: nowRFC3339(now), ChangeNote: strings.TrimSpace(request.Note),
	})
	document.Topic = request.Topic
	document.Text = request.Text
	document.Source = request.Source
	document.Authority = request.Authority
	document.AuthorityLabel = authorityLabel(request.Authority)
	document.CurrentVersion = nextVersion
	document.UpdatedAt = nowRFC3339(now)

	result := s.checkLocked(now)
	if err := s.store.Save(s.state); err != nil {
		return DocumentUpdateResult{}, err
	}
	return DocumentUpdateResult{Document: cloneDocument(*document), Check: result}, nil
}

func (s *Service) findConflict(id string) (*Conflict, error) {
	for index := range s.state.Conflicts {
		if s.state.Conflicts[index].ID == id {
			return &s.state.Conflicts[index], nil
		}
	}
	return nil, ErrNotFound
}

func (s *Service) findDocument(id string) (*Document, error) {
	for index := range s.state.Documents {
		if s.state.Documents[index].ID == id {
			return &s.state.Documents[index], nil
		}
	}
	return nil, ErrNotFound
}

func actionStatus(action string) (string, string, bool) {
	switch action {
	case "confirm":
		return StatusConfirmed, "确认存在冲突", true
	case "merge":
		return StatusMerged, "重复项已合并", true
	case "false_positive":
		return StatusFalsePositive, "标记为误报", true
	default:
		return "", "", false
	}
}

func statusSortRank(status string) int {
	switch status {
	case StatusReopened:
		return 0
	case StatusPending:
		return 1
	case StatusConfirmed:
		return 2
	case StatusMerged:
		return 3
	case StatusFalsePositive:
		return 4
	default:
		return 5
	}
}

func buildStats(documents []Document, conflicts []Conflict) Stats {
	stats := Stats{Documents: len(documents)}
	for _, document := range documents {
		stats.Versions += len(document.Versions)
	}
	for _, conflict := range conflicts {
		switch conflict.Status {
		case StatusPending:
			stats.Pending++
		case StatusReopened:
			stats.Reopened++
		case StatusConfirmed:
			stats.Confirmed++
		case StatusMerged:
			stats.Merged++
		case StatusFalsePositive:
			stats.FalsePositive++
		}
	}
	stats.Active = stats.Pending + stats.Reopened
	return stats
}

func buildActivity(conflicts []Conflict, limit int) []Activity {
	activity := make([]Activity, 0)
	for _, conflict := range conflicts {
		for _, event := range conflict.History {
			activity = append(activity, Activity{
				ConflictID: conflict.ID, Topic: conflict.Topic, Event: event,
			})
		}
	}
	sort.SliceStable(activity, func(i, j int) bool {
		if activity[i].Event.At == activity[j].Event.At {
			return activity[i].ConflictID < activity[j].ConflictID
		}
		return activity[i].Event.At > activity[j].Event.At
	})
	if len(activity) > limit {
		activity = activity[:limit]
	}
	return activity
}

func cloneConflict(conflict Conflict) Conflict {
	conflict.History = append([]HistoryEvent(nil), conflict.History...)
	return conflict
}

func cloneConflicts(conflicts []Conflict) []Conflict {
	result := make([]Conflict, len(conflicts))
	for index, conflict := range conflicts {
		result[index] = cloneConflict(conflict)
	}
	return result
}

func cloneDocument(document Document) Document {
	document.Versions = append([]DocumentVersion(nil), document.Versions...)
	return document
}

func cloneDocuments(documents []Document) []Document {
	result := make([]Document, len(documents))
	for index, document := range documents {
		result[index] = cloneDocument(document)
	}
	return result
}
