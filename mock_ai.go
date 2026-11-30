package main

import (
	"sort"
	"strings"
)

type clusterRule struct {
	Category string
	Key      string
	Name     string
	Summary  string
	Keywords []string
}

var clusterRules = []clusterRule{
	{
		Category: categoryProduct,
		Key:      "product_quality",
		Name:     "商品质量与做工",
		Summary:  "客户主要反馈到货后的质量、外观与材质问题，需重点检查批次质检和出库检查。",
		Keywords: []string{"质量", "瑕疵", "破损", "开裂", "划痕", "异味", "色差", "做工", "材质", "漏液", "变形", "掉漆", "污渍", "破损"},
	},
	{
		Category: categoryProduct,
		Key:      "product_function",
		Name:     "功能与性能",
		Summary:  "问题集中在产品功能异常与运行性能，建议复现故障并排查固件、硬件批次。",
		Keywords: []string{"故障", "卡顿", "闪退", "死机", "失灵", "无法使用", "异常", "噪音", "异响", "发热", "信号", "断连", "不工作", "无法加热", "无法开机"},
	},
	{
		Category: categoryProduct,
		Key:      "product_battery",
		Name:     "续航与充电",
		Summary:  "客户对续航时长和充电稳定性不满，建议核对宣传口径并检测电池批次。",
		Keywords: []string{"续航", "电池", "充电", "掉电", "耗电", "充不进", "充满", "电量", "待机"},
	},
	{
		Category: categoryProduct,
		Key:      "product_package",
		Name:     "包装与配件",
		Summary:  "投诉涉及包装完好度和配件完整度，需完善装箱复核与运输防护。",
		Keywords: []string{"包装", "配件", "缺少", "说明书", "赠品", "螺丝", "零件", "装箱", "防护", "压坏"},
	},
	{
		Category: categoryProduct,
		Key:      "product_spec",
		Name:     "尺寸与外观",
		Summary:  "客户反馈实物尺寸、颜色或外观与预期不符，建议优化商品页信息一致性。",
		Keywords: []string{"尺寸", "颜色", "外观", "色差", "偏小", "偏大", "样式", "款式", "实物"},
	},
	{
		Category: categoryProcess,
		Key:      "process_logistics",
		Name:     "物流与配送",
		Summary:  "问题集中在发货、配送和签收环节，建议联动承运商补齐异常件处理机制。",
		Keywords: []string{"物流", "快递", "发货", "配送", "到货", "签收", "包裹", "延迟", "派送", "运单", "未收到"},
	},
	{
		Category: categoryProcess,
		Key:      "process_refund",
		Name:     "退换货处理",
		Summary:  "客户对退款时效和退换审核进度不满，建议增加节点提醒与超时升级规则。",
		Keywords: []string{"退款", "退货", "换货", "审核", "退款进度", "退费", "退回", "退款单", "未退款"},
	},
	{
		Category: categoryProcess,
		Key:      "process_support",
		Name:     "客服响应",
		Summary:  "投诉指向客服响应速度和沟通质量，建议缩短转接链路并落实首问负责。",
		Keywords: []string{"客服", "回复", "电话", "态度", "等待", "沟通", "推诿", "转接", "排队", "人工", "没人理", "未回复"},
	},
	{
		Category: categoryProcess,
		Key:      "process_after_sales",
		Name:     "售后与维修",
		Summary:  "问题集中在预约、上门和维修履约，建议强化服务商派单与履约跟踪。",
		Keywords: []string{"售后", "维修", "保修", "上门", "安装", "返修", "师傅", "预约", "爽约", "工单"},
	},
	{
		Category: categoryProcess,
		Key:      "process_order",
		Name:     "订单与支付",
		Summary:  "客户反馈订单状态、优惠和支付处理异常，建议补齐订单异常自查与补偿流程。",
		Keywords: []string{"订单", "发票", "取消", "支付", "优惠", "价格", "扣款", "下单", "优惠券", "金额"},
	},
	{
		Category: categoryEnvironment,
		Key:      "environment_store",
		Name:     "门店环境与设施",
		Summary:  "投诉集中在门店卫生、设施与空间体验，建议加强巡检频次和现场责任分区。",
		Keywords: []string{"门店", "环境", "卫生", "灯光", "座位", "拥挤", "装修", "垃圾", "卫生间", "设施", "休息区", "店内"},
	},
	{
		Category: categoryEnvironment,
		Key:      "environment_queue",
		Name:     "排队与等候",
		Summary:  "客户对排队时长和现场引导不满，建议完善叫号、预估等待时间和高峰分流。",
		Keywords: []string{"排队", "等待", "等位", "叫号", "等候", "一小时", "进度", "分流"},
	},
	{
		Category: categoryEnvironment,
		Key:      "environment_parking",
		Name:     "停车与交通",
		Summary:  "问题涉及停车资源和到店路线指引，建议更新导航信息并协调周边车位。",
		Keywords: []string{"停车", "车位", "交通", "地址", "导航", "入口", "地铁", "开车", "周边"},
	},
	{
		Category: categoryEnvironment,
		Key:      "environment_climate",
		Name:     "温度与噪音",
		Summary:  "客户反馈现场温度、通风或噪音影响体验，建议纳入每日环境巡检指标。",
		Keywords: []string{"空调", "温度", "太冷", "太热", "冷", "热", "通风", "噪音", "很吵", "吵", "异味", "气味"},
	},
}

type Analysis struct {
	Category string
	Cluster  clusterRule
	Keywords []string
}

func analyzeComplaint(content string) Analysis {
	text := strings.ToLower(strings.TrimSpace(content))
	contextScores := map[string]int{
		categoryProduct:     contextScore(text, []string{"产品", "商品", "机器", "设备", "实物", "收到", "新买", "使用", "功能", "电池", "咖啡机", "净化器", "吸尘器"}),
		categoryProcess:     contextScore(text, []string{"订单", "客服", "退款", "退货", "物流", "快递", "售后", "师傅", "支付", "发票", "审核"}),
		categoryEnvironment: contextScore(text, []string{"门店", "到店", "店内", "现场", "店里", "前台", "停车", "排队", "座位", "卫生间", "环境"}),
	}

	bestScore := -1
	var best clusterRule
	bestKeywords := []string{}
	for _, rule := range clusterRules {
		score := contextScores[rule.Category]
		keywords := []string{}
		seen := map[string]bool{}
		for _, keyword := range rule.Keywords {
			if seen[keyword] {
				continue
			}
			seen[keyword] = true
			hits := strings.Count(text, keyword)
			if hits == 0 {
				continue
			}
			keywords = append(keywords, keyword)
			weight := 6
			if len([]rune(keyword)) >= 3 {
				weight = 9
			}
			score += weight + (hits-1)*2
		}
		if len(keywords) == 0 {
			continue
		}
		if score > bestScore {
			bestScore = score
			best = rule
			bestKeywords = keywords
		}
	}

	if bestScore < 0 {
		category := categoryProduct
		for _, candidate := range []string{categoryProcess, categoryEnvironment} {
			if contextScores[candidate] > contextScores[category] {
				category = candidate
			}
		}
		return Analysis{
			Category: category,
			Cluster: clusterRule{
				Category: category,
				Key:      "other_" + category,
				Name:     "其他" + categoryLabel(category) + "问题",
				Summary:  "当前反馈尚未形成稳定关键词聚类，建议由运营人员复看并归入更合适的主题。",
				Keywords: []string{},
			},
			Keywords: []string{},
		}
	}

	sort.SliceStable(bestKeywords, func(i, j int) bool {
		return len([]rune(bestKeywords[i])) > len([]rune(bestKeywords[j]))
	})
	if len(bestKeywords) > 5 {
		bestKeywords = bestKeywords[:5]
	}
	return Analysis{Category: best.Category, Cluster: best, Keywords: bestKeywords}
}

func contextScore(text string, markers []string) int {
	score := 0
	for _, marker := range markers {
		if strings.Contains(text, marker) {
			score += 4
		}
	}
	return score
}

func categoryLabel(category string) string {
	for _, meta := range categories {
		if meta.Key == category {
			return meta.Label
		}
	}
	return "其他"
}

func validCategory(category string) bool {
	for _, meta := range categories {
		if meta.Key == category {
			return true
		}
	}
	return false
}
