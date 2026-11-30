package model

import "unicode"

// stopWords 是聚类时忽略的高频通用词，避免把所有观点错误聚到一起。
var stopWords = map[string]bool{
	"我们": true, "需要": true, "可以": true, "一个": true, "没有": true,
	"通过": true, "方案": true, "问题": true, "系统": true, "业务": true,
	"数据": true, "服务": true, "拆分": true, "增加": true, "明显": true,
	"提前": true, "之前": true, "之后": true, "直接": true, "重新": true,
	"极端": true, "短暂": true, "立即": true, "盲目": true, "凭": true,
	"而": true, "并": true, "与": true, "及": true, "或": true,
	"先": true, "后": true, "更": true, "不": true, "的": true,
}

// tokenize 同时抽取中文二字词与英文/数字词。
// 二字词在本批笔记的短观点上召回率高，且完全依赖标准库实现。
func tokenize(text string) []string {
	runes := []rune(text)
	var tokens []string

	var ascii []rune
	flushASCII := func() {
		if len(ascii) >= 2 {
			tokens = append(tokens, string(ascii))
		}
		ascii = nil
	}

	var han []rune
	flushHan := func() {
		for i := 0; i+1 < len(han); i++ {
			token := string(han[i : i+2])
			if !stopWords[token] {
				tokens = append(tokens, token)
			}
		}
		han = nil
	}

	for _, r := range runes {
		switch {
		case isHan(r):
			flushASCII()
			han = append(han, r)
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			flushHan()
			ascii = append(ascii, unicode.ToLower(r))
		default:
			flushASCII()
			flushHan()
		}
	}
	flushASCII()
	flushHan()
	return tokens
}

func isHan(r rune) bool {
	return r >= 0x4e00 && r <= 0x9fff
}

func uniqueTokens(tokens []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(tokens))
	for _, t := range tokens {
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}
