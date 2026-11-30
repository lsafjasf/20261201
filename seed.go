package main

func seedDocuments() []Document {
	return []Document{
		{
			ID: "doc-recsys", Project: "推荐系统", Title: "推荐系统技术手册", Version: 1,
			Chapters: []Chapter{
				{
					ID: "rec-ch-math", Title: "数学基础",
					Paragraphs: []Paragraph{
						{ID: "rec-p1", Text: "向量是线性空间中的基本元素，具有大小和方向。矩阵可以看作向量的有序排列，维度决定了线性空间的结构。"},
						{ID: "rec-p2", Text: "内积与范数定义了向量之间的距离度量，是后续相似度计算的数学基础。"},
					},
				},
				{
					ID: "rec-ch-train", Title: "模型训练",
					Paragraphs: []Paragraph{
						{ID: "rec-p3", Text: "训练完成后，模型将每个物品编码为稠密向量，这些 embedding 向量捕获了语义信息，可用于最近邻检索。"},
						{ID: "rec-p4", Text: "召回阶段从全量物品库中快速筛选候选集，召回率直接影响推荐效果的上限。"},
						{ID: "rec-p5", Text: "每次训练任务结束后会保存模型快照，便于回滚到历史 checkpoint 进行对比实验。"},
						{ID: "rec-p6", Text: "向量索引采用 HNSW 算法构建，索引质量决定了检索阶段的召回率与延迟。"},
					},
				},
			},
		},
		{
			ID: "doc-shop", Project: "电商平台", Title: "平台运营手册", Version: 1,
			Chapters: []Chapter{
				{
					ID: "shop-ch-after", Title: "售后管理",
					Paragraphs: []Paragraph{
						{ID: "shop-p1", Text: "当批次商品存在质量缺陷时，平台需协助商家发布召回公告，召回范围以订单批次为准。"},
					},
				},
				{
					ID: "shop-ch-search", Title: "搜索与缓存",
					Paragraphs: []Paragraph{
						{ID: "shop-p2", Text: "搜索服务的索引每十分钟增量构建一次，索引分片数量直接影响查询延迟。"},
						{ID: "shop-p3", Text: "热点商品详情页启用多级缓存，缓存失效时间设置为五分钟，以降低数据库压力。"},
					},
				},
			},
		},
	}
}
