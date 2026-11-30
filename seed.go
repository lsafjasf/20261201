package main

import "time"

const demoSource = `我们并不是突然失去了专注力。更准确地说，是注意力被一套鼓励不断切换的环境重新训练了。工作消息、短视频和无穷无尽的信息流，都在争夺同一段有限的时间。

一个典型的工作日常常被通知切成十几段。每次从任务中抬头，大脑都需要额外的时间重新进入状态；这段被浪费的时间，被称为注意力残留。

比被打断更隐蔽的，是永远在线带来的心理成本。即使没有新消息，我们也习惯性地检查手机，仿佛停下来就会错过什么。

短视频则把这种切换变成了自动反应。不确定的奖励、随时出现的下一条内容，让大脑持续期待下一次刺激。延迟满足因此变得更难，而不是更简单。

多任务处理看似提高了效率，实际上增加了切换成本。我们以为自己在同时推进几件事，结果只是频繁地在不同任务之间支付认知税。

恢复专注不能只依靠意志力。更可靠的办法，是重新设计环境：关闭非必要通知，为重要任务预留完整的时间块，并允许自己在深度工作后真正休息。

专注不是一种天赋，而是一种被环境持续塑造的能力。当我们为注意力设置边界，深度工作才会重新变得可能。`

func seedArticles() []*Article {
	now := time.Now().UTC()
	createdAt := now.Add(-2 * time.Hour)
	finalOutline := seedOutline()
	oldOutline := cloneNodes(finalOutline)
	oldOutline[0].Title = "问题浮现 · 我们越来越难以专注"
	oldOutline[1].Children[0], oldOutline[1].Children[1] = oldOutline[1].Children[1], oldOutline[1].Children[0]
	oldOutline[2].Children[0].Children = append(oldOutline[2].Children[0].Children, Node{
		ID:        "n_demo_old_1",
		Title:     "常见误区：远离手机就能专注",
		CorePoint: "真正的问题不只是设备本身，而是我们尚未为注意力建立清晰的边界。",
	})

	versionOne := Version{
		Number:    1,
		Title:     "注意力为什么消失了",
		Thesis:    "专注力并没有消失，它正在被即时反馈和持续在线的工作方式重新分配。",
		Outline:   oldOutline,
		CreatedAt: createdAt,
		Note:      "模型初稿",
	}
	versionTwo := Version{
		Number:    2,
		Title:     "为什么我们越来越难专注",
		Thesis:    "专注力并没有消失，它正在被即时反馈和持续在线的工作方式重新分配。",
		Outline:   cloneNodes(finalOutline),
		CreatedAt: now.Add(-12 * time.Minute),
		Note:      "完成结构调整",
	}

	article := &Article{
		ID:          "art_demo_focus",
		Source:      demoSource,
		CreatedAt:   createdAt,
		UpdatedAt:   now.Add(-12 * time.Minute),
		LastSavedAt: now.Add(-12 * time.Minute),
		Draft: Draft{
			Title:     versionTwo.Title,
			Thesis:    versionTwo.Thesis,
			Outline:   cloneNodes(finalOutline),
			UpdatedAt: now.Add(-12 * time.Minute),
		},
		Versions: []Version{versionOne, versionTwo},
	}
	article.History = []HistoryEntry{
		{ID: "h_demo_5", Action: "save", Label: "保存版本", Detail: "保存为文章版本 v2", At: now.Add(-12 * time.Minute), Version: 2},
		{ID: "h_demo_4", Action: "delete", Label: "删除节点", Detail: "删除节点「常见误区：远离手机就能专注」", At: now.Add(-24 * time.Minute)},
		{ID: "h_demo_3", Action: "reorder", Label: "调整顺序", Detail: "将「多任务切换的隐性成本」移到「短视频为何停不下来」之前", At: now.Add(-38 * time.Minute)},
		{ID: "h_demo_2", Action: "title", Label: "修改标题", Detail: "文章标题改为「为什么我们越来越难专注」", At: now.Add(-51 * time.Minute)},
		{ID: "h_demo_1", Action: "generate", Label: "生成提纲", Detail: "模型生成 3 级提纲，共 16 个节点", At: createdAt, Version: 1},
	}
	return []*Article{article}
}

func seedOutline() []Node {
	return []Node{
		{
			ID:        "n_demo_101",
			Title:     "问题浮现 · 专注正在变成稀缺品",
			CorePoint: "我们并非突然失去专注力，而是被一套鼓励不断切换的环境重新训练了。",
			Children: []Node{
				{
					ID:        "n_demo_111",
					Title:     "被通知切碎的工作日",
					CorePoint: "每次从任务中抬头，大脑都需要额外时间重新进入状态，这段损耗就是注意力残留。",
					Children: []Node{{
						ID:        "n_demo_1111",
						Title:     "注意力残留",
						CorePoint: "频繁切换不会让任务更快完成，只会让每件事都留下未收尾的认知尾巴。",
					}},
				},
				{
					ID:        "n_demo_112",
					Title:     "永远在线的心理成本",
					CorePoint: "即使没有新消息，习惯性检查手机也在持续消耗本可用于深度思考的带宽。",
					Children: []Node{{
						ID:        "n_demo_1121",
						Title:     "恢复窗口正在消失",
						CorePoint: "当碎片时间被信息流填满，大脑失去了从高压任务中恢复的必要间隙。",
					}},
				},
			},
		},
		{
			ID:        "n_demo_201",
			Title:     "深层原因 · 即时反馈改写了期待",
			CorePoint: "即时反馈让大脑越来越难接受延迟满足，也让切换变成一种自动反应。",
			Children: []Node{
				{
					ID:        "n_demo_211",
					Title:     "短视频为何停不下来",
					CorePoint: "不确定的奖励和随时出现的下一条内容，让大脑持续期待下一次刺激。",
					Children: []Node{{
						ID:        "n_demo_2111",
						Title:     "可变奖励机制",
						CorePoint: "真正让人上瘾的不是内容本身，而是下一次滑动可能带来惊喜的预期。",
					}},
				},
				{
					ID:        "n_demo_212",
					Title:     "多任务切换的隐性成本",
					CorePoint: "我们以为自己在同时推进几件事，实际上只是在不同任务之间反复支付认知税。",
					Children: []Node{{
						ID:        "n_demo_2121",
						Title:     "认知切换成本",
						CorePoint: "任务越复杂，切换后重新加载上下文所需的时间就越长，错误率也越高。",
					}},
				},
			},
		},
		{
			ID:        "n_demo_301",
			Title:     "重建路径 · 把专注交还给环境",
			CorePoint: "恢复专注不能只依靠意志力，更可靠的办法是重新设计时间、设备与工作边界。",
			Children: []Node{
				{
					ID:        "n_demo_311",
					Title:     "给注意力设置边界",
					CorePoint: "关闭非必要通知，并为重要任务预留不被打断的完整时间块。",
					Children: []Node{{
						ID:        "n_demo_3111",
						Title:     "单任务时间块",
						CorePoint: "一次只处理一个明确目标，让开始和结束都拥有清晰的上下文。",
					}},
				},
				{
					ID:        "n_demo_312",
					Title:     "为深度工作留下缓冲",
					CorePoint: "深度工作之后需要真正的休息，而不是用另一种信息刺激覆盖疲劳。",
					Children: []Node{{
						ID:        "n_demo_3121",
						Title:     "每周复盘",
						CorePoint: "记录被打断的来源与时段，才能持续优化自己的注意力环境。",
					}},
				},
			},
		},
	}
}
