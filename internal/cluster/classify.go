package cluster

import (
	"fmt"
	"sort"

	"faqcluster/internal/mock"
	"faqcluster/internal/model"
)

// classify decides where a new question goes: an existing group when the
// match is stable, an existing candidate group when the match is moderate,
// otherwise a freshly created candidate group. It returns the chosen group
// ID, the best similarity, and whether a new candidate group was created.
func (e *Engine) classify(st *model.State, centroids map[string][]float64, vec []float64, text, now string) (string, float64, bool) {
	type hit struct {
		gid string
		sim float64
	}
	var hits []hit
	for gid, c := range centroids {
		if c == nil {
			continue
		}
		hits = append(hits, hit{gid, mock.Cosine(vec, c)})
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].sim > hits[j].sim })

	if len(hits) > 0 && hits[0].sim >= stableSim {
		margin := hits[0].sim
		if len(hits) > 1 {
			margin = hits[0].sim - hits[1].sim
		}
		if margin >= stableMargin {
			return hits[0].gid, hits[0].sim, false
		}
	}
	// Not a stable match: aggregate into the best candidate group if close enough.
	for _, h := range hits {
		if st.Groups[h.gid].Kind == model.KindCandidate && h.sim >= candidateJoin {
			return h.gid, h.sim, false
		}
	}
	// Cannot be stably classified: create a new candidate group.
	gid := fmt.Sprintf("g%d", st.NextGroup)
	st.NextGroup++
	st.Groups[gid] = &model.Group{
		ID:          gid,
		Name:        e.model.SuggestName([]string{text}),
		Kind:        model.KindCandidate,
		QuestionIDs: nil,
		CreatedAt:   now,
	}
	return gid, 0, true
}
