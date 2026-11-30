// Package cluster implements the incremental FAQ clustering engine on top of
// the versioned store. Every mutation (import, merge, split, rename, promote)
// is committed through store.Mutate, so failures never corrupt existing state
// and every change is recorded in history.
package cluster

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"faqcluster/internal/mock"
	"faqcluster/internal/model"
	"faqcluster/internal/store"
)

// Classification thresholds for the mock model.
const (
	stableSim     = 0.50 // assign to an existing group above this similarity
	stableMargin  = 0.08 // required lead over the second-best group
	candidateJoin = 0.18 // join an existing candidate group above this
)

// Engine wires the store and the (mock) model together.
type Engine struct {
	store *store.Store
	model *mock.Model
}

// New creates an Engine.
func New(st *store.Store, m *mock.Model) *Engine {
	return &Engine{store: st, model: m}
}

// ImportItem is one incoming question.
type ImportItem struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// Outcome describes what happened to one imported question.
type Outcome struct {
	ID      string  `json:"id"`
	Text    string  `json:"text"`
	Status  string  `json:"status"` // assigned | joined_candidate | new_candidate | duplicate
	GroupID string  `json:"groupId,omitempty"`
	Group   string  `json:"group,omitempty"`
	Sim     float64 `json:"sim,omitempty"`
}

// ImportReport summarizes one import batch.
type ImportReport struct {
	Batch      int       `json:"batch"`
	Version    int       `json:"version"`
	Total      int       `json:"total"`
	Imported   int       `json:"imported"`
	Duplicates int       `json:"duplicates"`
	Outcomes   []Outcome `json:"outcomes"`
}

func normalizeText(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

func textHash(s string) string {
	sum := sha1.Sum([]byte(normalizeText(s)))
	return hex.EncodeToString(sum[:])
}

var errEmptyImport = errors.New("import payload contains no usable questions")

// Import incrementally folds new questions into the existing grouping.
// Existing questions are never moved and existing groups are never renamed,
// so manual edits survive every import. The whole batch is one atomic
// mutation: any failure (including a mock-model error) leaves state untouched.
func (e *Engine) Import(items []ImportItem) (*ImportReport, error) {
	var report *ImportReport
	err := e.store.Mutate("import", fmt.Sprintf("导入 %d 条问题", len(items)), func(st *model.State) error {
		// Precompute embeddings and centroids for the working copy.
		vecs := map[string][]float64{}
		for id, q := range st.Questions {
			v, err := e.model.Embed(q.Text)
			if err != nil {
				return fmt.Errorf("embed existing %s: %w", id, err)
			}
			vecs[id] = v
		}
		centroidOf := func(g *model.Group) []float64 {
			var vs [][]float64
			for _, qid := range g.QuestionIDs {
				vs = append(vs, vecs[qid])
			}
			return mock.Centroid(vs)
		}
		centroids := map[string][]float64{}
		for id, g := range st.Groups {
			centroids[id] = centroidOf(g)
		}

		seenHash := map[string]bool{}
		for _, q := range st.Questions {
			seenHash[q.TextHash] = true
		}

		st.Batch++
		report = &ImportReport{Batch: st.Batch, Total: len(items)}
		now := time.Now().UTC().Format(time.RFC3339)

		for i, item := range items {
			text := strings.TrimSpace(item.Text)
			if text == "" {
				return fmt.Errorf("question %d: empty text", i)
			}
			id := strings.TrimSpace(item.ID)
			if id == "" {
				id = "q-" + textHash(text)[:12]
			}
			hash := textHash(text)
			if _, dup := st.Questions[id]; dup || seenHash[hash] {
				report.Duplicates++
				report.Outcomes = append(report.Outcomes, Outcome{ID: id, Text: text, Status: "duplicate"})
				continue
			}
			vec, err := e.model.Embed(text)
			if err != nil {
				return fmt.Errorf("embed %s: %w", id, err)
			}
			gid, sim, isNew := e.classify(st, centroids, vec, text, now)
			q := &model.Question{ID: id, Text: text, TextHash: hash, GroupID: gid, Batch: st.Batch}
			st.Questions[id] = q
			g := st.Groups[gid]
			g.QuestionIDs = append(g.QuestionIDs, id)
			vecs[id] = vec
			seenHash[hash] = true
			centroids[gid] = centroidOf(g)

			status := "assigned"
			switch {
			case isNew:
				status = "new_candidate"
			case g.Kind == model.KindCandidate:
				status = "joined_candidate"
			}
			report.Imported++
			report.Outcomes = append(report.Outcomes, Outcome{
				ID: id, Text: text, Status: status, GroupID: gid, Group: g.Name, Sim: sim,
			})
		}
		report.Version = st.Version + 1
		return nil
	})
	if err != nil {
		return nil, err
	}
	if report.Imported == 0 && report.Duplicates == 0 {
		return nil, errEmptyImport
	}
	return report, nil
}
