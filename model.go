package main

import "strings"

// MockModel 本地 mock 打标签模型：基于标签名称/同义词的关键词匹配，
// 按主题、对象、来源三个维度给出候选标签。确定性输出，便于测试。
type MockModel struct{}

// Suggest 对一篇文章给出候选标签名称（未归并）。
// source 维度额外匹配文章的来源字段。
func (MockModel) Suggest(db *DB, a *Article) []string {
	text := strings.ToLower(a.Title + "\n" + a.Content)
	src := strings.ToLower(a.Source)
	var out []string
	for _, t := range db.Tags {
		corpus := text
		if t.Dimension == DimSource {
			corpus = src + "\n" + text
		}
		if containsAny(corpus, t.Name) || containsAny(corpus, t.Synonyms...) {
			out = append(out, t.Name)
		}
	}
	return out
}

func containsAny(corpus string, needles ...string) bool {
	for _, n := range needles {
		n = strings.ToLower(strings.TrimSpace(n))
		if n != "" && strings.Contains(corpus, n) {
			return true
		}
	}
	return false
}
