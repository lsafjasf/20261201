package report

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"
)

const MissingTitle = "缺失来源"

type Paragraph struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type Source struct {
	ID          string `json:"id"`
	Number      int    `json:"number"`
	Title       string `json:"title"`
	URL         string `json:"url,omitempty"`
	Author      string `json:"author,omitempty"`
	Publisher   string `json:"publisher,omitempty"`
	PublishedAt string `json:"publishedAt,omitempty"`
	AccessedAt  string `json:"accessedAt,omitempty"`
	Note        string `json:"note,omitempty"`
	Missing     bool   `json:"missing"`
}

type Report struct {
	ID         string      `json:"id"`
	Title      string      `json:"title"`
	Paragraphs []Paragraph `json:"paragraphs"`
	Sources    []Source    `json:"sources"`
	CreatedAt  time.Time   `json:"createdAt"`
	UpdatedAt  time.Time   `json:"updatedAt"`
}

func NewID(prefix string) string {
	var buf [6]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return prefix + "-" + strings.ReplaceAll(time.Now().Format("150405.000000"), ".", "")
	}
	return prefix + "-" + hex.EncodeToString(buf[:])
}

func (r *Report) EnsureShape(now time.Time) {
	if strings.TrimSpace(r.ID) == "" {
		r.ID = NewID("report")
	}
	if strings.TrimSpace(r.Title) == "" {
		r.Title = "未命名来源报告"
	}
	if r.Paragraphs == nil {
		r.Paragraphs = []Paragraph{}
	}
	if r.Sources == nil {
		r.Sources = []Source{}
	}
	for i := range r.Paragraphs {
		if strings.TrimSpace(r.Paragraphs[i].ID) == "" {
			r.Paragraphs[i].ID = NewID("p")
		}
	}
	for i := range r.Sources {
		if strings.TrimSpace(r.Sources[i].ID) == "" {
			r.Sources[i].ID = NewID("src")
		}
	}
	if r.CreatedAt.IsZero() {
		r.CreatedAt = now
	}
	r.UpdatedAt = now
}
