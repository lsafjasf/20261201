package store

import (
	"time"

	"notemerger/internal/domain"
)

func (s *Store) ListNotes() []domain.Note {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.Note, len(s.db.Notes))
	copy(out, s.db.Notes)
	return out
}

func (s *Store) GetNote(id string) (domain.Note, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, n := range s.db.Notes {
		if n.ID == id {
			return n, nil
		}
	}
	return domain.Note{}, ErrNotFound
}

type NewNoteInput struct {
	Title   string   `json:"title"`
	Author  string   `json:"author"`
	Tags    []string `json:"tags"`
	Content string   `json:"content"`
}

// CreateNote 追加新笔记。任何合并操作都不会回写该数据。
func (s *Store) CreateNote(in NewNoteInput) (domain.Note, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	note := domain.Note{
		ID:        s.newID("note"),
		Title:     in.Title,
		Author:    in.Author,
		Tags:      in.Tags,
		Content:   in.Content,
		Points:    splitPoints(in.Content),
		CreatedAt: now,
		UpdatedAt: now,
	}
	if note.Tags == nil {
		note.Tags = []string{}
	}
	s.db.Notes = append(s.db.Notes, note)
	if err := s.persistLocked(); err != nil {
		return domain.Note{}, err
	}
	return note, nil
}

func splitPoints(content string) []domain.Point {
	var points []domain.Point
	id := 0
	buf := ""
	flush := func() {
		if buf == "" {
			return
		}
		id++
		points = append(points, domain.Point{
			ID:      pointID(id),
			Content: buf,
		})
		buf = ""
	}
	for _, r := range content {
		switch r {
		case '\n', '。', '；', ';':
			flush()
		default:
			buf += string(r)
		}
	}
	flush()
	return points
}

func pointID(n int) string {
	return "p" + itoa(n)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
