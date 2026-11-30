// Package mockmodel 用本地关键词规则模拟“模型”的主题聚类与情绪识别，
// 不依赖任何外部服务或运行时框架。
package mockmodel

import (
	"strings"
)

const (
	SentimentPositive = "positive"
	SentimentNegative = "negative"
	SentimentNeutral  = "neutral"
)

// Topic 描述一个可识别的主题：稳定 key、默认展示名与关键词表。
type Topic struct {
	Key      string
	Name     string
	Keywords []string
}

// Topics 返回内置主题，顺序即匹配优先级。
func Topics() []Topic {
	return []Topic{
		{Key: "login", Name: "登录与账号", Keywords: []string{
			"登录", "登陆", "账号", "帐户", "注册", "验证码", "密码", "认证", "实名", "登不上", "闪退登录",
		}},
		{Key: "payment", Name: "支付与计费", Keywords: []string{
			"支付", "付款", "扣费", "退款", "账单", "续费", "会员", "发票", "充值", "扣款", "自动续费", "订单",
		}},
		{Key: "performance", Name: "性能与稳定性", Keywords: []string{
			"卡顿", "慢", "闪退", "崩溃", "卡死", "加载", "延迟", "黑屏", "白屏", "死机", "响应", "缓冲",
		}},
		{Key: "ui", Name: "界面与交互", Keywords: []string{
			"界面", "按钮", "字体", "颜色", "排版", "交互", "深色", "暗黑", "适配", "图标", "页面设计",
		}},
		{Key: "notification", Name: "消息与通知", Keywords: []string{
			"通知", "推送", "提醒", "消息", "红点", "弹窗", "打扰",
		}},
		{Key: "data", Name: "数据与同步", Keywords: []string{
			"同步", "数据丢失", "丢失", "备份", "导出", "上传", "保存失败", "记录消失", "云端",
		}},
		{Key: "support", Name: "客服与售后", Keywords: []string{
			"客服", "售后", "人工", "投诉", "回复", "工单", "客服电话",
		}},
	}
}

const (
	OtherKey  = "other"
	OtherName = "其他问题"
)

// ClassifyTopic 返回反馈命中的主题 key；没有命中时为 other。
// 命中关键词最多的主题胜出，平局时取优先级更高（索引更小）的主题。
func ClassifyTopic(content string) string {
	text := strings.ToLower(content)
	bestKey := OtherKey
	bestScore := 0
	for _, topic := range Topics() {
		score := 0
		for _, keyword := range topic.Keywords {
			if strings.Contains(text, strings.ToLower(keyword)) {
				score++
			}
		}
		if score > bestScore {
			bestScore = score
			bestKey = topic.Key
		}
	}
	return bestKey
}

// TopicName 返回主题 key 对应的默认展示名。
func TopicName(key string) string {
	for _, topic := range Topics() {
		if topic.Key == key {
			return topic.Name
		}
	}
	return OtherName
}

var positiveWords = []string{
	"好用", "喜欢", "满意", "赞", "不错", "方便", "流畅", "稳定", "棒", "优秀", "给力", "感谢", "表扬",
}

var negativeWords = []string{
	"差", "烂", "垃圾", "失望", "卡顿", "闪退", "崩溃", "扣费", "退款", "投诉", "慢", "黑屏", "白屏",
	"烦", "难用", "恶心", "坑", "骗", "故障", "报错", "错误", "失败", "登不上", "无法", "不能用", "气死",
}

// AnalyzeSentiment 用情绪词典做粗粒度打分，返回 positive/negative/neutral。
func AnalyzeSentiment(content string) string {
	text := strings.ToLower(content)
	positive := countHits(text, positiveWords)
	negative := countHits(text, negativeWords)
	switch {
	case negative > positive:
		return SentimentNegative
	case positive > negative:
		return SentimentPositive
	default:
		return SentimentNeutral
	}
}

// MockScore 模拟模型给出的置信度分数，仅用于代表原话排序，范围 0~1。
// 规则：命中主题关键词越多、文本信息量越大，分数越高，完全可复现。
func MockScore(content string) float64 {
	text := strings.ToLower(content)
	hits := 0
	for _, topic := range Topics() {
		for _, keyword := range topic.Keywords {
			if strings.Contains(text, strings.ToLower(keyword)) {
				hits++
			}
		}
	}
	lengthScore := float64(len([]rune(content))) / 120.0
	if lengthScore > 1 {
		lengthScore = 1
	}
	score := 0.45 + float64(hits)*0.08 + lengthScore*0.27
	if score > 0.99 {
		score = 0.99
	}
	return score
}

func countHits(text string, words []string) int {
	total := 0
	for _, word := range words {
		if strings.Contains(text, word) {
			total++
		}
	}
	return total
}
