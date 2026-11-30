package main

import (
	"math"
	"time"
)

const (
	weightRelevance  = 0.55 // 内容相关
	weightFreshness  = 0.25 // 新鲜度
	weightNovelty    = 0.20 // 与已读的差异（低重复）
	freshnessTauDays = 21.0 // 新鲜度时间常数
	nearDupThreshold = 0.92 // 与已读相似度超过该值视为重复，直接排除
	mmrLambda        = 0.7  // MMR 中综合分权重，其余为多样性
	topicMaxPerList  = 2    // 同一主题在单页推荐中的上限
)

// Recommendation 是返回给前端的单条推荐。
type Recommendation struct {
	Doc         Document `json:"doc"`
	Score       float64  `json:"score"`
	Relevance   float64  `json:"relevance"`
	Freshness   float64  `json:"freshness"`
	Duplication float64  `json:"duplication"`
	HitPassage  string   `json:"hitPassage"`
	Diff        string   `json:"diff"`
	Pinned      bool     `json:"pinned"`
}

type scored struct {
	doc   Document
	vec   []float64
	score float64
	rel   float64
	fresh float64
	dup   float64
	hit   string
	diff  string
}

// Recommender 组合 mock 模型与打分策略。
type Recommender struct {
	model *MockModel
	now   func() time.Time
}

func NewRecommender(m *MockModel) *Recommender {
	return &Recommender{model: m, now: time.Now}
}

// Recommend 生成推荐列表：先过滤反馈状态，再综合打分，
// 最后用 MMR 与主题上限保证多样性，固定的条目置顶。
func (r *Recommender) Recommend(docs []Document, reads []string, feedback map[string]Feedback, limit int) []Recommendation {
	readSet := map[string]bool{}
	var readVecs [][]float64
	readKeywordSet := map[string]bool{}
	negVec := make([]float64, r.model.Dims)
	negCount := 0

	byID := map[string]Document{}
	for _, d := range docs {
		byID[d.ID] = d
	}
	for _, id := range reads {
		readSet[id] = true
		if d, ok := byID[id]; ok {
			readVecs = append(readVecs, r.model.Embed(joinText(d)))
			for _, kw := range r.model.Keywords(joinText(d), 40) {
				readKeywordSet[kw] = true
			}
		}
	}

	// 用户画像 = 已读向量之和 − 标记无关的向量均值（负反馈立即生效）。
	profile := make([]float64, r.model.Dims)
	for _, v := range readVecs {
		for i := range profile {
			profile[i] += v[i]
		}
	}
	for id, fb := range feedback {
		if !fb.Irrelevant {
			continue
		}
		if d, ok := byID[id]; ok {
			v := r.model.Embed(joinText(d))
			for i := range negVec {
				negVec[i] += v[i]
			}
			negCount++
		}
	}
	if negCount > 0 {
		for i := range profile {
			profile[i] -= 0.6 * negVec[i] / float64(negCount)
		}
	}
	profile = normalize(profile)

	var pinned []Recommendation
	var pool []scored
	for _, d := range docs {
		fb := feedback[d.ID]
		if fb.Ignored || fb.Irrelevant || readSet[d.ID] {
			continue // 忽略 / 无关 / 已读：立即排除
		}
		vec := r.model.Embed(joinText(d))
		rel := cosine(profile, vec)
		dup := maxCosine(vec, readVecs)
		if fb.Pinned {
			pinned = append(pinned, Recommendation{
				Doc: d, Score: 1, Relevance: round3(rel), Freshness: 1,
				Duplication: round3(dup), HitPassage: r.hitPassage(d, profile),
				Diff: r.diffText(d, readKeywordSet), Pinned: true,
			})
			continue
		}
		if dup >= nearDupThreshold {
			continue // 与已读内容近乎重复
		}
		fresh := freshness(d.PublishedAt, r.now())
		pool = append(pool, scored{
			doc: d, vec: vec, rel: rel, fresh: fresh, dup: dup,
			score: weightRelevance*rel + weightFreshness*fresh + weightNovelty*(1-dup),
			hit:   r.hitPassage(d, profile),
			diff:  r.diffText(d, readKeywordSet),
		})
	}

	selected := mmrSelect(pool, limit)
	out := make([]Recommendation, 0, len(pinned)+len(selected))
	out = append(out, pinned...)
	for _, s := range selected {
		out = append(out, Recommendation{
			Doc: s.doc, Score: round3(s.score), Relevance: round3(s.rel),
			Freshness: round3(s.fresh), Duplication: round3(s.dup),
			HitPassage: s.hit, Diff: s.diff,
		})
	}
	return out
}

// mmrSelect 贪心 MMR：每轮在综合分与已选集合相似度之间权衡，
// 并对同一主题施加数量上限，避免推荐结果过度集中。
func mmrSelect(pool []scored, limit int) []scored {
	var selected []scored
	topicCount := map[string]int{}
	remaining := append([]scored(nil), pool...)
	for len(selected) < limit && len(remaining) > 0 {
		bestIdx, bestVal := -1, math.Inf(-1)
		for i, c := range remaining {
			if topicCount[c.doc.Topic] >= topicMaxPerList {
				continue
			}
			maxSim := 0.0
			for _, s := range selected {
				if sim := cosine(c.vec, s.vec); sim > maxSim {
					maxSim = sim
				}
			}
			val := mmrLambda*c.score - (1-mmrLambda)*maxSim
			if val > bestVal {
				bestIdx, bestVal = i, val
			}
		}
		if bestIdx < 0 {
			break // 剩余条目全部触发主题上限
		}
		selected = append(selected, remaining[bestIdx])
		topicCount[remaining[bestIdx].doc.Topic]++
		remaining = append(remaining[:bestIdx], remaining[bestIdx+1:]...)
	}
	return selected
}

// hitPassage 返回与用户画像最相似的段落，作为命中段落。
func (r *Recommender) hitPassage(d Document, profile []float64) string {
	best, bestSim := "", math.Inf(-1)
	for _, p := range d.Paragraphs {
		if sim := cosine(profile, r.model.Embed(p)); sim > bestSim {
			best, bestSim = p, sim
		}
	}
	return best
}

// diffText 找出候选资料中已读语料未覆盖的关键词，交给 mock 模型生成差异说明。
func (r *Recommender) diffText(d Document, readKeywordSet map[string]bool) string {
	var novel []string
	for _, kw := range r.model.Keywords(joinText(d), 12) {
		if len([]rune(kw)) < 2 {
			continue
		}
		if !readKeywordSet[kw] {
			novel = append(novel, kw)
		}
	}
	return r.model.DiffSummary(d.Title, novel)
}

func freshness(published, now time.Time) float64 {
	age := now.Sub(published).Hours() / 24
	if age < 0 {
		age = 0
	}
	return math.Exp(-age / freshnessTauDays)
}

func maxCosine(vec []float64, others [][]float64) float64 {
	max := 0.0
	for _, o := range others {
		if s := cosine(vec, o); s > max {
			max = s
		}
	}
	return max
}

func joinText(d Document) string {
	text := d.Title + " " + d.Topic
	for _, p := range d.Paragraphs {
		text += " " + p
	}
	return text
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }
