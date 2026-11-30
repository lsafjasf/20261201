package store

import "notemerger/internal/domain"

import "time"

func seedTime() time.Time {
	return time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC)
}

// seedNotes 内置若干研究笔记，首次启动且数据文件不存在时写入。
func seedNotes() []domain.Note {
	base := seedTime()
	notes := []domain.Note{
		{
			ID:        "note_seed_1",
			Title:     "微服务拆分实践复盘",
			Author:    "林岚",
			Tags:      []string{"架构", "微服务"},
			Content:   seedContent1,
			CreatedAt: base,
			UpdatedAt: base,
		},
		{
			ID:        "note_seed_2",
			Title:     "电商系统架构调研",
			Author:    "周越",
			Tags:      []string{"架构", "电商"},
			Content:   seedContent2,
			CreatedAt: base.AddDate(0, 0, 2),
			UpdatedAt: base.AddDate(0, 0, 2),
		},
		{
			ID:        "note_seed_3",
			Title:     "缓存一致性方案笔记",
			Author:    "陈默",
			Tags:      []string{"缓存", "一致性"},
			Content:   seedContent3,
			CreatedAt: base.AddDate(0, 0, 4),
			UpdatedAt: base.AddDate(0, 0, 4),
		},
		{
			ID:        "note_seed_4",
			Title:     "消息队列落地踩坑记录",
			Author:    "高远",
			Tags:      []string{"消息队列", "可靠性"},
			Content:   seedContent4,
			CreatedAt: base.AddDate(0, 0, 6),
			UpdatedAt: base.AddDate(0, 0, 6),
		},
		{
			ID:        "note_seed_5",
			Title:     "单体演进与可观测性总结",
			Author:    "林岚",
			Tags:      []string{"可观测性", "演进"},
			Content:   seedContent5,
			CreatedAt: base.AddDate(0, 0, 8),
			UpdatedAt: base.AddDate(0, 0, 8),
		},
	}
	for i := range notes {
		notes[i].Points = splitPoints(notes[i].Content)
	}
	return notes
}

const seedContent1 = `单体应用按业务领域边界拆分为多个微服务，拆分粒度先粗后细
服务间同步调用引入了分布式事务难题，我们用最终一致性替代强一致
服务数量增加后，本地联调成本明显上升，需要契约测试支撑
数据库随服务拆分，每个服务独享自己的数据库，禁止跨库直连
可观测性必须先行，日志指标链路追踪三件套在拆分前就准备好
拆分初期发布频率不升反降，团队需要时间适应新的协作边界`

const seedContent2 = `按业务域拆分服务后，团队边界与系统边界对齐，沟通成本下降
大促链路依赖多级缓存，热点数据走本地缓存加分布式缓存
缓存与数据库一致性采用延迟双删加消息队列补偿
服务网格承担了服务发现和限流熔断，业务代码不再重复实现
同步调用链路过长会放大故障，核心链路增加了异步化改造
容量规划基于压测数据，而不是凭经验估算机器数量`

const seedContent3 = `缓存击穿通过互斥锁加逻辑过期组合方案解决
延迟双删在读写并发极端情况下仍有短暂不一致窗口
消息队列重试要保证幂等，否则补偿会制造重复数据
本地缓存适合变更极少的热点配置，失效靠广播通知
一致性要求高的数据直接读库，不把缓存当作权威存储
监控缓存命中率与延迟，命中率骤降往往是故障前兆`

const seedContent4 = `消息队列把同步调用改为异步，显著削峰但增加了链路排障难度
消费者必须保证幂等，生产端重复投递是常态而不是异常
死信队列兜底无法立即处理的消息，并配套人工介入流程
消息积压先排查下游慢查询，盲目扩容消费者可能压垮数据库
最终一致性方案依赖消息补偿，业务方要接受短暂的数据延迟
顺序消息只在单分区内成立，扩容分区需要重新评估顺序语义`

const seedContent5 = `单体走向分布式后，统一日志格式是可观测性的第一块拼图
链路追踪要贯穿网关、服务与消息队列，异步链路靠消息 ID 串联
指标体系先定义黄金四指标，再按业务补充自定义指标
可观测性平台建设早于服务拆分，避免拆完之后变成黑盒
告警要基于用户影响面收敛，告警风暴会让值班团队麻木
服务边界调整后仪表盘与告警规则也要同步迁移`
