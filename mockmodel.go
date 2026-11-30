package main

import (
	"crypto/sha1"
	"encoding/hex"
	"math"
	"sort"
	"strings"
	"unicode"
)

type intentRule struct {
	key       string
	intent    string
	canonical string
	keywords  []string
	gaps      []string
}

var intentRules = []intentRule{
	{
		key: "export-report", intent: "报表导出",
		canonical: "如何导出报表？",
		keywords:  []string{"导出", "下载", "导成", "导不出", "csv", "excel表格", "数据表"},
		gaps:      []string{"导出入口", "文件格式", "下载失败排查"},
	},
	{
		key: "invoice", intent: "发票开具",
		canonical: "如何开具发票？",
		keywords:  []string{"发票", "开票", "抬头", "税号", "增票", "专票", "电子票"},
		gaps:      []string{"开票流程", "电子发票", "抬头变更"},
	},
	{
		key: "refund", intent: "退款到账",
		canonical: "退款多久到账？",
		keywords:  []string{"退款", "退钱", "退的钱", "退费", "到账", "原路退回"},
		gaps:      []string{"到账时效", "退款失败", "退款进度"},
	},
	{
		key: "login-code", intent: "登录验证",
		canonical: "登录验证码收不到怎么办？",
		keywords:  []string{"验证码", "登录", "登陆", "登不进", "登不进去", "无法登录", "账号锁定"},
		gaps:      []string{"验证码延迟", "登录失败原因", "账号解锁"},
	},
	{
		key: "permission", intent: "成员权限",
		canonical: "如何给成员分配权限？",
		keywords:  []string{"权限", "授权", "成员", "管理员", "角色", "子账号", "看不到数据"},
		gaps:      []string{"角色说明", "权限边界", "成员管理"},
	},
	{
		key: "bulk-import", intent: "批量导入",
		canonical: "如何批量导入数据？",
		keywords:  []string{"导入", "批量", "上传", "模板"},
		gaps:      []string{"导入格式", "失败原因", "批量上限"},
	},
	{
		key: "logistics", intent: "物流查询",
		canonical: "如何查询物流进度？",
		keywords:  []string{"物流", "快递", "发货", "配送", "运单"},
		gaps:      []string{"物流入口", "节点说明", "异常件处理"},
	},
	{
		key: "coupon", intent: "优惠券规则",
		canonical: "优惠券可以叠加使用吗？",
		keywords:  []string{"优惠券", "折扣券", "满减", "券叠加"},
		gaps:      []string{"叠加规则", "使用门槛", "失效说明"},
	},
	{
		key: "rate-limit", intent: "接口限流",
		canonical: "API 调用被限流怎么办？",
		keywords:  []string{"限流", "api", "429", "调用频率", "请求过多"},
		gaps:      []string{"限流阈值", "重试策略", "配额申请"},
	},
	{
		key: "subscription", intent: "订阅续费",
		canonical: "如何关闭自动续费？",
		keywords:  []string{"续费", "订阅", "套餐", "到期", "自动扣费"},
		gaps:      []string{"续费入口", "扣费说明", "套餐变更"},
	},
	{
		key: "dashboard-metric", intent: "指标口径",
		canonical: "看板指标是怎么计算的？",
		keywords:  []string{"看板", "指标", "统计口径", "转化率", "数据对不上"},
		gaps:      []string{"口径说明", "统计延迟", "数据核对"},
	},
}

type MockModel struct {
	Threshold float64
}

func NewMockModel() *MockModel {
	return &MockModel{Threshold: 0.56}
}

func (m *MockModel) Info() ModelInfo {
	return ModelInfo{
		Name:        "Echo Mock Clustering",
		Version:     "v1.3-local",
		Mode:        "deterministic / offline",
		Threshold:   m.Threshold,
		Description: "本地规则与字符相似度模型，不上传任何问法；跨租户、部门、会话按意图归并。",
	}
}

func normalizeQuestion(question string) string {
	lower := strings.ToLower(strings.TrimSpace(question))
	var b strings.Builder
	for _, r := range lower {
		switch {
		case unicode.IsSpace(r):
			continue
		case unicode.IsPunct(r):
			continue
		case unicode.IsSymbol(r):
			continue
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func cleanDisplayQuestion(question string) string {
	q := strings.TrimSpace(question)
	q = strings.TrimRight(q, "。；;")
	if q == "" {
		return "未命名问题"
	}
	return q
}

func (m *MockModel) Classify(question string) Classification {
	normalized := normalizeQuestion(question)
	bestScore, bestWeight := 0, 0
	var bestRule *intentRule
	var bestTerms []string
	for _, rule := range intentRules {
		matched := make([]string, 0, 3)
		weight := 0
		for _, keyword := range rule.keywords {
			if strings.Contains(normalized, strings.ReplaceAll(keyword, " ", "")) {
				matched = append(matched, keyword)
				weight += len([]rune(keyword))
			}
		}
		if len(matched) > bestScore || (len(matched) == bestScore && weight > bestWeight) {
			bestScore, bestWeight = len(matched), weight
			bestRule = &rule
			bestTerms = matched
		}
	}
	if bestRule != nil {
		return Classification{
			Signature:  "intent:" + bestRule.key,
			Intent:     bestRule.intent,
			Canonical:  bestRule.canonical,
			Confidence: math.Min(0.99, 0.78+float64(bestScore)*0.07),
			Terms:      bestTerms,
			Method:     "intent-rules",
		}
	}

	tokens := meaningfulTokens(normalized, nil)
	if len(tokens) == 0 {
		tokens = []string{normalized}
	}
	key := strings.Join(tokens, "|")
	hash := sha1.Sum([]byte(key))
	return Classification{
		Signature:  "custom:" + hex.EncodeToString(hash[:])[:12],
		Intent:     "待归类主题",
		Canonical:  cleanDisplayQuestion(question),
		Confidence: 0.62,
		Terms:      tokens,
		Method:     "token-clustering",
	}
}

func (m *MockModel) Similarity(questionA, questionB string) float64 {
	a := m.Classify(questionA)
	b := m.Classify(questionB)
	if a.Signature == b.Signature && a.Signature != "" {
		return 1
	}
	tokensA := meaningfulTokens(normalizeQuestion(questionA), a.Terms)
	tokensB := meaningfulTokens(normalizeQuestion(questionB), b.Terms)
	return jaccard(tokensA, tokensB)
}

func (m *MockModel) IsSame(a Classification, topicSignature string, topicQuestion, question string) bool {
	if topicSignature != "" && topicSignature == a.Signature {
		return true
	}
	return m.Similarity(topicQuestion, question) >= m.Threshold
}

var stopWords = []string{
	"怎么", "怎样", "如何", "为什么", "为何", "哪里", "在哪", "在哪儿",
	"可以", "能否", "能不能", "是否", "请问", "一下", "我想", "需要", "帮我",
	"这个", "那个", "现在", "已经", "还是", "就是", "但是", "因为", "所以",
	"操作", "问题", "情况", "处理", "功能", "时候", "一个", "没有", "什么",
}

var synonymGroups = map[string][]string{
	"export":       {"导出", "下载", "导成", "输出", "保存为"},
	"report":       {"报表", "报告", "数据表", "统计表"},
	"invoice":      {"发票", "开票", "抬头", "税号"},
	"refund":       {"退款", "退钱", "退费", "原路退回"},
	"login":        {"登录", "登陆", "验证码", "账号"},
	"permission":   {"权限", "授权", "角色", "管理员"},
	"import":       {"导入", "上传", "批量", "模板"},
	"logistics":    {"物流", "快递", "发货", "配送", "运单"},
	"coupon":       {"优惠券", "折扣", "满减", "券"},
	"rate-limit":   {"限流", "429", "频率", "请求过多"},
	"subscription": {"续费", "订阅", "套餐", "扣费"},
}

func meaningfulTokens(normalized string, seed []string) []string {
	result := make(map[string]struct{})
	for _, group := range synonymGroups {
		for _, word := range group {
			if strings.Contains(normalized, word) {
				result[group[0]] = struct{}{}
				break
			}
		}
	}
	for _, serviceWord := range stopWords {
		normalized = strings.ReplaceAll(normalized, serviceWord, " ")
	}
	if len(seed) > 0 {
		for _, token := range seed {
			if len([]rune(token)) >= 2 && !isStopToken(token) {
				result[token] = struct{}{}
			}
		}
	}
	runes := []rune(strings.ReplaceAll(normalized, " ", ""))
	for i := 0; i < len(runes)-1; i++ {
		bigram := string(runes[i : i+2])
		if !strings.Contains(bigram, "的") && !strings.Contains(bigram, "了") {
			result[bigram] = struct{}{}
		}
	}
	tokens := make([]string, 0, len(result))
	for token := range result {
		tokens = append(tokens, token)
	}
	sort.Strings(tokens)
	return tokens
}

func isStopToken(token string) bool {
	if _, ok := synonymGroups[token]; ok {
		return false
	}
	for _, word := range stopWords {
		if token == word {
			return true
		}
	}
	return false
}

func jaccard(a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	setA := make(map[string]struct{}, len(a))
	setB := make(map[string]struct{}, len(b))
	for _, token := range a {
		setA[token] = struct{}{}
	}
	for _, token := range b {
		setB[token] = struct{}{}
	}
	inter := 0
	for token := range setA {
		if _, ok := setB[token]; ok {
			inter++
		}
	}
	union := len(setA) + len(setB) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}
