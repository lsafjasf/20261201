package main

import (
	"fmt"
	"sort"
	"strings"
)

type sense struct {
	Domain   string
	Meaning  string
	Keywords []string
}

var termSenses = map[string][]sense{
	"向量": {
		{Domain: "线性代数", Meaning: "具有大小和方向的数学对象，是线性空间的基本元素，可参与加法与数乘运算。", Keywords: []string{"线性", "矩阵", "维度", "空间", "内积", "范数", "方向"}},
		{Domain: "机器学习", Meaning: "模型输出的稠密数值表示（embedding），用于捕获语义信息并支持最近邻检索。", Keywords: []string{"模型", "训练", "embedding", "语义", "检索", "稠密", "编码"}},
	},
	"召回": {
		{Domain: "信息检索", Meaning: "从全量候选集中快速筛选出相关子集的阶段，召回率衡量相关结果被找全的程度。", Keywords: []string{"候选", "检索", "推荐", "筛选", "召回率", "索引"}},
		{Domain: "产品质量", Meaning: "针对存在缺陷的商品批次，由商家或平台发起的回收/下架流程，通常以公告形式发布。", Keywords: []string{"商品", "缺陷", "公告", "批次", "质量", "订单"}},
	},
	"快照": {
		{Domain: "模型管理", Meaning: "训练任务在某一时刻保存的模型参数副本（checkpoint），用于回滚与对比实验。", Keywords: []string{"模型", "训练", "checkpoint", "回滚", "实验", "版本"}},
		{Domain: "数据存储", Meaning: "某一时刻磁盘或数据卷状态的只读副本，可用于快速恢复与备份。", Keywords: []string{"磁盘", "备份", "恢复", "数据", "只读", "副本"}},
	},
	"索引": {
		{Domain: "向量检索", Meaning: "面向向量数据的近似最近邻索引（如 HNSW），决定检索阶段的召回率与延迟。", Keywords: []string{"向量", "HNSW", "检索", "召回率", "最近邻"}},
		{Domain: "搜索与数据库", Meaning: "为加速查询而维护的有序数据结构，可按分片拆分并支持增量构建。", Keywords: []string{"查询", "搜索", "分片", "构建", "数据库", "延迟"}},
	},
	"缓存": {
		{Domain: "应用架构", Meaning: "在应用层保存热点数据副本以减少后端压力的机制，通常带有失效时间。", Keywords: []string{"热点", "失效", "数据库", "压力", "详情页", "多级"}},
		{Domain: "计算机硬件", Meaning: "位于 CPU 与内存之间的高速存储层，用于缩短指令与数据的访问延迟。", Keywords: []string{"CPU", "内存", "硬件", "指令", "高速"}},
	},
}

func ExtractTerms(text string) []string {
	var terms []string
	for term := range termSenses {
		if strings.Contains(text, term) {
			terms = append(terms, term)
		}
	}
	sort.Strings(terms)
	return terms
}

// MockExplain 是本地 mock 模型：根据段落文本与各义项的关键词重合度消歧。
func MockExplain(term, paragraphText string) (domain, definition string, err error) {
	senses, ok := termSenses[term]
	if !ok {
		return "", "", fmt.Errorf("mock 模型不认识术语 %q", term)
	}
	best, bestScore := senses[0], -1
	for _, sn := range senses {
		score := 0
		for _, kw := range sn.Keywords {
			if strings.Contains(paragraphText, kw) {
				score++
			}
		}
		if score > bestScore {
			best, bestScore = sn, score
		}
	}
	definition = fmt.Sprintf("[%s] %s（mock 模型依据当前段落上下文消歧，命中 %d 个上下文关键词）",
		best.Domain, best.Meaning, bestScore)
	return best.Domain, definition, nil
}
