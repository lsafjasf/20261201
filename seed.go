package main

import "time"

type seedComplaint struct {
	customer string
	channel  string
	content  string
	hoursAgo int
}

var seedComplaints = []seedComplaint{
	{"周女士", "在线客服", "新买的咖啡机用了三天就无法加热，客服让我自己拆机检查，太离谱了。", 8},
	{"陈先生", "电话", "快递显示已签收，但门口没有包裹，物流客服一直没有回复，不知道找谁处理。", 20},
	{"林女士", "小程序", "周六到店人很多，休息区地面有垃圾，卫生间也没有及时清理。", 34},
	{"王先生", "在线客服", "无线吸尘器充满电只能用五分钟，续航和商品页面宣传完全不符。", 52},
	{"赵女士", "售后工单", "退货申请提交一周仍未审核，退款进度也一直查不到。", 68},
	{"吴先生", "电话", "前台叫号屏坏了，排队一小时也没人告知进度，现场非常混乱。", 88},
	{"程女士", "在线客服", "联系人工客服排队二十分钟，问题被转接三次还没有解决。", 110},
	{"孙先生", "小程序", "门店周边停车位很少，导航还把我们带到已经关闭的入口。", 136},
	{"郑女士", "售后工单", "收到的陶瓷杯边缘有破损，外包装也湿了，希望尽快换货。", 164},
	{"黄先生", "在线客服", "预约上门维修后师傅两次爽约，也没有提前电话通知。", 192},
	{"何女士", "电话", "空气净化器运行时有明显异响，夜间根本没法使用。", 220},
	{"高先生", "小程序", "空调温度太低，靠窗座位一直有机器噪音，体验很差。", 252},
	{"罗女士", "在线客服", "订单缺少安装螺丝和说明书，导致家具无法正常组装。", 286},
	{"梁先生", "电话", "取消订单后优惠券没有退回，支付金额也显示异常。", 320},
	{"苏女士", "在线客服", "沙发的颜色和页面色差很大，尺寸也比标注的小一圈。", 360},
	{"唐先生", "小程序", "商品到货后发现底部有明显划痕，材质摸起来也很粗糙。", 402},
	{"许女士", "电话", "退款已经到账，但金额少了运费，客服说需要再审核三天。", 446},
	{"冯先生", "在线客服", "下单时显示有赠品，收到后却没有，客服只说库存不足。", 490},
	{"韩女士", "售后工单", "维修师傅更换零件后机器仍然故障，售后又要求重新排队。", 540},
	{"曹先生", "电话", "配送时间改了两次都没有短信通知，请假在家等了一下午。", 600},
	{"彭女士", "小程序", "店内灯光很暗，座位也很拥挤，带孩子来体验很不方便。", 660},
	{"曾先生", "在线客服", "门店排队系统不显示预计等待时间，工作人员态度也很冷淡。", 735},
	{"邓女士", "电话", "地下停车场的入口封闭，绕了三圈才找到临时车位。", 810},
	{"萧先生", "售后工单", "电饭煲使用第二天就跳闸，换了插座还是一样，存在安全隐患。", 900},
	{"刘女士", "在线客服", "申请换货后旧件已经寄回，但新商品一直没有发出。", 1020},
	{"袁先生", "小程序", "商品页面写的是静音款，实际运行噪音很大，感觉被误导。", 1160},
	{"蒋女士", "电话", "门店卫生间没有纸巾，休息区空调滴水，现场没人处理。", 1320},
	{"沈先生", "在线客服", "客服承诺 24 小时回复，现在已经第三天了仍未收到电话。", 1480},
	{"叶女士", "售后工单", "洗衣机安装预约被改了三次，每次都要重新等待。", 1700},
	{"潘先生", "小程序", "收到的耳机只有一只可以连接，另一只始终没有声音。", 1960},
}

func newSeedData(now time.Time) StoreData {
	data := StoreData{Version: 1, Complaints: []Complaint{}, Topics: []Topic{}, Imports: []ImportBatch{}}
	store := &Store{data: data}
	for _, seed := range seedComplaints {
		analysis := analyzeComplaint(seed.content)
		occurredAt := now.Add(-time.Duration(seed.hoursAgo) * time.Hour)
		existingTopics := len(store.data.Topics)
		topic := store.findOrCreateTopicLocked(analysis, occurredAt)
		if len(store.data.Topics) > existingTopics {
			topic.CreatedAt = occurredAt
			topic.UpdatedAt = occurredAt
		}
		for _, keyword := range analysis.Keywords {
			topic.Keywords = appendUnique(topic.Keywords, keyword)
		}
		store.data.Complaints = append(store.data.Complaints, Complaint{
			ID:          newID("c"),
			Customer:    seed.customer,
			Channel:     seed.channel,
			Content:     seed.content,
			OccurredAt:  occurredAt,
			ImportedAt:  now,
			Category:    analysis.Category,
			ClusterKey:  analysis.Cluster.Key,
			TopicID:     topic.ID,
			Source:      "seed",
			SourceLabel: "示例数据",
		})
	}
	sortTopicsByCategory(&store.data)
	store.data.Imports = append(store.data.Imports, ImportBatch{
		ID:        newID("imp"),
		FileName:  "初始示例数据",
		Count:     len(store.data.Complaints),
		CreatedAt: now.Add(-2 * time.Hour),
	})
	return store.data
}

func sortTopicsByCategory(data *StoreData) {
	order := map[string]int{categoryProduct: 0, categoryProcess: 1, categoryEnvironment: 2}
	for i := 1; i < len(data.Topics); i++ {
		for j := i; j > 0 && order[data.Topics[j].Category] < order[data.Topics[j-1].Category]; j-- {
			data.Topics[j], data.Topics[j-1] = data.Topics[j-1], data.Topics[j]
		}
	}
}
