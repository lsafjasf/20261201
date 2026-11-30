package main

import (
	"strings"
	"time"
)

// MockModel 是本地 mock 模型：用规则把自然语言解析为条件树，
// 同时产出歧义澄清项与未识别字段。生产环境可替换为真实 LLM。
type MockModel struct {
	Docs []Document
	Now  time.Time
}

type Option struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Ambiguity 描述一处需要用户澄清的歧义。
type Ambiguity struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Question string   `json:"question"`
	Options  []Option `json:"options"`
}

// ParseResult 是解析结果：可编辑条件树 + 预计范围 + 歧义 + 未识别字段。
type ParseResult struct {
	Tree          *Node       `json:"tree"`
	Estimate      int         `json:"estimate"`
	Total         int         `json:"total"`
	Ambiguities   []Ambiguity `json:"ambiguities"`
	UnknownFields []string    `json:"unknown_fields"`
	Blocked       bool        `json:"blocked"` // 存在未识别字段时停止应用
}

// Parse 解析自然语言查询；clarifications 携带用户对歧义的选择。
func (m *MockModel) Parse(query string, clarifications map[string]string) *ParseResult {
	toks := tokenize(query)
	p := &parser{toks: toks, m: m, clar: clarifications, ambSeq: map[string]int{}}
	tree := p.parseOr()
	if tree == nil {
		tree = &Node{Type: "group", Op: "and"}
	}
	res := &ParseResult{Tree: tree, Total: len(m.Docs)}
	res.Ambiguities = p.ambs
	res.UnknownFields = Validate(tree)
	res.Blocked = len(res.UnknownFields) > 0
	if !res.Blocked {
		if matched, err := Apply(tree, m.Docs); err == nil {
			res.Estimate = len(matched)
		}
	}
	return res
}

// ---- 分词 ----

type token struct {
	kind string // lp, rp, and, or, not, clause
	text string
}

var andWords = []string{"并且", "而且", "同时", "以及", "和", "且", "，", "、"}
var orWords = []string{"或者", "或"}
var notWords = []string{"不是", "不要", "排除", "没有", "不"}

func matchAny(s string, words []string) string {
	for _, w := range words {
		if strings.HasPrefix(s, w) {
			return w
		}
	}
	return ""
}

// tokenize 把查询切成结构词与条件子句。否定词独立成 token，
// 其作用域由解析器明确限定为紧随的一个因子（条件或括号组）。
func tokenize(query string) []token {
	var toks []token
	var buf strings.Builder
	flush := func() {
		if strings.TrimSpace(buf.String()) != "" {
			toks = append(toks, token{kind: "clause", text: buf.String()})
		}
		buf.Reset()
	}
	s := query
	for len(s) > 0 {
		switch {
		case strings.HasPrefix(s, "（") || strings.HasPrefix(s, "("):
			flush()
			toks = append(toks, token{kind: "lp"})
			s = s[1:]
		case strings.HasPrefix(s, "）") || strings.HasPrefix(s, ")"):
			flush()
			toks = append(toks, token{kind: "rp"})
			s = s[1:]
		default:
			matched := false
			for _, set := range []struct {
				words []string
				kind  string
			}{{andWords, "and"}, {orWords, "or"}, {notWords, "not"}} {
				if w := matchAny(s, set.words); w != "" {
					flush()
					toks = append(toks, token{kind: set.kind})
					s = s[len(w):]
					matched = true
					break
				}
			}
			if !matched {
				r := []rune(s)
				buf.WriteRune(r[0])
				s = s[len(string(r[0])):]
			}
		}
	}
	flush()
	return toks
}

// ---- 递归下降解析：or 优先级最低，not 只绑定下一个因子 ----

type parser struct {
	toks   []token
	pos    int
	m      *MockModel
	clar   map[string]string
	ambs   []Ambiguity
	ambSeq map[string]int
}

func (p *parser) peek() *token {
	if p.pos < len(p.toks) {
		return &p.toks[p.pos]
	}
	return nil
}

func (p *parser) parseOr() *Node {
	left := p.parseAnd()
	if left == nil {
		return nil
	}
	children := []*Node{left}
	for p.peek() != nil && p.peek().kind == "or" {
		p.pos++
		if right := p.parseAnd(); right != nil {
			children = append(children, right)
		}
	}
	if len(children) == 1 {
		return left
	}
	return &Node{Type: "group", Op: "or", Children: children}
}

func (p *parser) parseAnd() *Node {
	left := p.parseUnary()
	if left == nil {
		return nil
	}
	children := []*Node{left}
	for p.peek() != nil && p.peek().kind == "and" {
		p.pos++
		if right := p.parseUnary(); right != nil {
			children = append(children, right)
		}
	}
	if len(children) == 1 {
		return left
	}
	return &Node{Type: "group", Op: "and", Children: children}
}

func (p *parser) parseUnary() *Node {
	if p.peek() != nil && p.peek().kind == "not" {
		p.pos++
		inner := p.parseUnary()
		if inner == nil {
			return nil
		}
		inner.Negated = !inner.Negated
		return inner
	}
	return p.parsePrimary()
}

func (p *parser) parsePrimary() *Node {
	t := p.peek()
	if t == nil {
		return nil
	}
	if t.kind == "lp" {
		p.pos++
		inner := p.parseOr()
		if p.peek() != nil && p.peek().kind == "rp" {
			p.pos++
		}
		return inner
	}
	if t.kind != "clause" {
		return nil
	}
	p.pos++
	return p.m.parseClause(strings.TrimSpace(t.text), p)
}

// ambID 生成确定性的歧义 ID，保证澄清映射可回放。
func (p *parser) ambID(kind, key string) string {
	base := "amb_" + kind + "_" + key
	p.ambSeq[base]++
	if p.ambSeq[base] > 1 {
		return base + "_" + itoa(p.ambSeq[base])
	}
	return base
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
