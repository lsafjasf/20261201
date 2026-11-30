// Package model 是本地 mock 的“合并模型”：
// 不依赖任何外部服务，用关键词打分聚类生成主题与段落，
// 并在每个段落上保留观点的原始笔记出处。
package model

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"notemerger/internal/domain"
)

const Name = "local-mock-keyword-cluster/v1"

type seed struct {
	key     string
	label   string
	aliases []string
}

// seeds 的顺序也是打分相同时的优先级顺序。
var seeds = []seed{
	{"cache", "缓存设计与一致性", []string{"缓存"}},
	{"observe", "可观测性建设", []string{"可观测", "监控", "日志", "指标", "告警", "仪表盘"}},
	{"trace", "链路治理与异步调用", []string{"链路", "追踪", "网关"}},
	{"mq", "消息队列与可靠性", []string{"消息", "队列", "消费", "投递", "死信", "积压", "分区", "幂等"}},
	{"consistency", "分布式事务与一致性", []string{"一致", "事务"}},
	{"split", "服务拆分与团队边界", []string{"拆分", "单体", "边界", "联调"}},
	{"resilience", "流量治理与容量规划", []string{"熔断", "限流", "网格", "压测", "容量"}},
}

type pointRec struct {
	source domain.SourcePoint
	tokens map[string]bool
	seed   string
}

// Generate 根据勾选的笔记生成合并稿（尚未持久化，ID 由 store 分配）。
func Generate(notes []domain.Note) domain.Merge {
	now := time.Now().UTC()
	recs := buildRecords(notes)
	df := documentFrequency(recs)

	groups := map[string][]pointRec{}
	var order []string
	for _, rec := range recs {
		if _, ok := groups[rec.seed]; !ok {
			order = append(order, rec.seed)
		}
		groups[rec.seed] = append(groups[rec.seed], rec)
	}

	themes := make([]domain.Theme, 0, len(order))
	for _, key := range order {
		theme := buildTheme(key, groups[key], df, now)
		themes = append(themes, theme)
	}

	noteIDs := make([]string, 0, len(notes))
	for _, n := range notes {
		noteIDs = append(noteIDs, n.ID)
	}
	return domain.Merge{
		Title:         fmt.Sprintf("研究笔记合并稿（基于 %d 篇笔记）", len(notes)),
		SourceNoteIDs: noteIDs,
		ModelName:     Name,
		Status:        domain.StatusDraft,
		Themes:        themes,
	}
}

func buildRecords(notes []domain.Note) []pointRec {
	var recs []pointRec
	for _, note := range notes {
		for _, point := range note.Points {
			tokenList := tokenize(point.Content)
			tokens := map[string]bool{}
			for _, t := range tokenList {
				tokens[t] = true
			}
			recs = append(recs, pointRec{
				source: domain.SourcePoint{
					NoteID:    note.ID,
					NoteTitle: note.Title,
					PointID:   point.ID,
					Content:   point.Content,
				},
				tokens: tokens,
				seed:   classify(point.Content),
			})
		}
	}
	return recs
}

// classify 用主题别名出现次数打分，最高分获胜，平分时按 seeds 顺序。
func classify(content string) string {
	best := ""
	bestScore := 0
	for _, sd := range seeds {
		score := 0
		for _, alias := range sd.aliases {
			score += strings.Count(content, alias)
		}
		if score > bestScore {
			bestScore = score
			best = sd.key
		}
	}
	if best == "" {
		return "other"
	}
	return best
}

func documentFrequency(recs []pointRec) map[string]int {
	df := map[string]int{}
	for _, rec := range recs {
		for token := range rec.tokens {
			df[token]++
		}
	}
	return df
}

func seedLabel(key string) string {
	for _, sd := range seeds {
		if sd.key == key {
			return sd.label
		}
	}
	return "其他观点"
}

func seedAliases(key string) map[string]bool {
	out := map[string]bool{}
	for _, sd := range seeds {
		if sd.key != key {
			continue
		}
		for _, alias := range sd.aliases {
			for _, token := range tokenize(alias) {
				out[token] = true
			}
		}
	}
	return out
}

// buildTheme 在主题内部再做一次观点聚合，生成段落。
func buildTheme(key string, recs []pointRec, df map[string]int, now time.Time) domain.Theme {
	clusters := clusterWithinTheme(key, recs, df)
	paragraphs := make([]domain.Paragraph, 0, len(clusters))
	keywords := themeKeywords(recs)
	for _, cluster := range clusters {
		paragraphs = append(paragraphs, buildParagraph(cluster, now))
	}
	return domain.Theme{
		ID:         "theme_" + key,
		Name:       seedLabel(key),
		Keywords:   keywords,
		Paragraphs: paragraphs,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
}

func themeKeywords(recs []pointRec) []string {
	count := map[string]int{}
	for _, rec := range recs {
		for token := range rec.tokens {
			count[token]++
		}
	}
	type kv struct {
		token string
		n     int
	}
	var ranked []kv
	for token, n := range count {
		if n >= 2 {
			ranked = append(ranked, kv{token, n})
		}
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].n != ranked[j].n {
			return ranked[i].n > ranked[j].n
		}
		return ranked[i].token < ranked[j].token
	})
	limit := 5
	if len(ranked) < limit {
		limit = len(ranked)
	}
	out := make([]string, 0, limit)
	for i := 0; i < limit; i++ {
		out = append(out, ranked[i].token)
	}
	return out
}
