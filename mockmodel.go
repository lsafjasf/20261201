package main

import (
	"fmt"
	"hash/fnv"
	"math"
	"strings"
	"unicode"
)

// MockModel 模拟本地模型服务：embedding 与摘要均确定性生成，
// 接口形态与真实模型调用一致，便于日后替换为远程实现。
type MockModel struct {
	Dims int
}

func NewMockModel() *MockModel { return &MockModel{Dims: 256} }

// Embed 将文本映射为归一化向量（基于词项哈希的确定性 mock）。
func (m *MockModel) Embed(text string) []float64 {
	vec := make([]float64, m.Dims)
	for _, tok := range tokenize(text) {
		h := fnv.New64a()
		_, _ = h.Write([]byte(tok))
		sum := h.Sum64()
		idx := int(sum % uint64(m.Dims))
		sign := 1.0
		if sum&(1<<63) != 0 {
			sign = -1
		}
		vec[idx] += sign
	}
	return normalize(vec)
}

// DiffSummary 模拟生成式模型：根据候选资料的新颖关键词，
// 产出“与已读内容的不同点”描述。
func (m *MockModel) DiffSummary(docTitle string, novel []string) string {
	if len(novel) == 0 {
		return "与已读内容高度重合，仅表述方式不同，无实质性新信息。"
	}
	show := novel
	if len(show) > 5 {
		show = show[:5]
	}
	return fmt.Sprintf("《%s》涉及已读材料未覆盖的要点：%s。",
		docTitle, strings.Join(show, "、"))
}

// Keywords 提取文本中权重最高的若干词项（mock 的关键词抽取）。
func (m *MockModel) Keywords(text string, limit int) []string {
	freq := map[string]int{}
	for _, tok := range tokenize(text) {
		freq[tok]++
	}
	type kv struct {
		k string
		v int
	}
	pairs := make([]kv, 0, len(freq))
	for k, v := range freq {
		pairs = append(pairs, kv{k, v})
	}
	for i := 0; i < len(pairs); i++ {
		for j := i + 1; j < len(pairs); j++ {
			if pairs[j].v > pairs[i].v ||
				(pairs[j].v == pairs[i].v && pairs[j].k < pairs[i].k) {
				pairs[i], pairs[j] = pairs[j], pairs[i]
			}
		}
	}
	out := make([]string, 0, limit)
	for i := 0; i < len(pairs) && i < limit; i++ {
		out = append(out, pairs[i].k)
	}
	return out
}

var stopwords = map[string]bool{
	"的": true, "了": true, "和": true, "与": true, "在": true,
	"是": true, "对": true, "为": true, "及": true, "等": true,
	"the": true, "a": true, "an": true, "of": true, "to": true,
	"and": true, "in": true, "is": true, "for": true, "with": true,
}

// tokenize 同时支持英文单词与中文二元切分，保证中文语料可检索。
func tokenize(text string) []string {
	text = strings.ToLower(text)
	var tokens []string
	var word strings.Builder
	var cjk []rune
	flushWord := func() {
		if word.Len() >= 2 && !stopwords[word.String()] {
			tokens = append(tokens, word.String())
		}
		word.Reset()
	}
	flushCJK := func() {
		for _, r := range cjk {
			tokens = append(tokens, string(r))
		}
		for i := 0; i+1 < len(cjk); i++ {
			tokens = append(tokens, string(cjk[i:i+2]))
		}
		cjk = cjk[:0]
	}
	for _, r := range text {
		switch {
		case unicode.Is(unicode.Han, r):
			flushWord()
			cjk = append(cjk, r)
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			flushCJK()
			word.WriteRune(r)
		default:
			flushWord()
			flushCJK()
		}
	}
	flushWord()
	flushCJK()
	return tokens
}

func normalize(vec []float64) []float64 {
	var norm float64
	for _, v := range vec {
		norm += v * v
	}
	norm = math.Sqrt(norm)
	if norm == 0 {
		return vec
	}
	for i := range vec {
		vec[i] /= norm
	}
	return vec
}

func cosine(a, b []float64) float64 {
	if len(a) == 0 || len(b) == 0 || len(a) != len(b) {
		return 0
	}
	var dot float64
	for i := range a {
		dot += a[i] * b[i]
	}
	return dot
}
