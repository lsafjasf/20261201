package model

import (
	"testing"

	"notemerger/internal/domain"
)

func testNotes() []domain.Note {
	return []domain.Note{
		{
			ID:    "n1",
			Title: "笔记甲",
			Points: []domain.Point{
				{ID: "p1", Content: "服务拆分要按业务领域边界推进"},
				{ID: "p2", Content: "可观测性建设要早于服务拆分"},
			},
		},
		{
			ID:    "n2",
			Title: "笔记乙",
			Points: []domain.Point{
				{ID: "p1", Content: "单体应用拆分时团队边界需要同步调整"},
				{ID: "p2", Content: "缓存与数据库一致性采用消息队列补偿"},
				{ID: "p3", Content: "链路追踪要贯穿网关和消息队列"},
			},
		},
	}
}

func TestGenerateGroupsByThemeAndKeepsSources(t *testing.T) {
	merge := Generate(testNotes())

	if merge.ModelName != Name {
		t.Fatalf("模型名 = %q, 期望 %q", merge.ModelName, Name)
	}
	if len(merge.Themes) < 2 {
		t.Fatalf("主题数 = %d, 期望至少 2", len(merge.Themes))
	}

	totalSources := 0
	seenSource := map[string]bool{}
	for _, theme := range merge.Themes {
		if len(theme.Paragraphs) == 0 {
			t.Fatalf("主题 %s 没有段落", theme.Name)
		}
		for _, para := range theme.Paragraphs {
			if len(para.Sources) == 0 {
				t.Fatalf("段落 %s 缺少来源", para.ID)
			}
			for _, src := range para.Sources {
				totalSources++
				key := src.NoteID + "/" + src.PointID
				if seenSource[key] {
					t.Fatalf("观点 %s 被重复归入多个段落", key)
				}
				seenSource[key] = true
				if src.NoteTitle == "" || src.Content == "" {
					t.Fatalf("来源信息不完整: %+v", src)
				}
			}
		}
	}

	if totalSources != 5 {
		t.Fatalf("来源观点总数 = %d, 期望 5", totalSources)
	}

	var splitTheme *domain.Theme
	for i := range merge.Themes {
		if merge.Themes[i].ID == "theme_split" {
			splitTheme = &merge.Themes[i]
		}
	}
	if splitTheme == nil {
		t.Fatal("期望出现服务拆分主题")
	}

	noteCount := map[string]bool{}
	for _, para := range splitTheme.Paragraphs {
		for _, src := range para.Sources {
			noteCount[src.NoteID] = true
		}
	}
	if len(noteCount) < 2 {
		t.Fatal("拆分主题应同时保留两篇笔记的观点出处")
	}
}

func TestClassify(t *testing.T) {
	cases := map[string]string{
		"缓存击穿通过互斥锁解决":      "cache",
		"消息队列消费者必须保证幂等":    "mq",
		"链路追踪贯穿网关":         "trace",
		"可观测性平台建设早于服务拆分":   "observe",
		"分布式事务用最终一致性替代强一致": "consistency",
		"单体应用按业务领域边界拆分":    "split",
		"服务网格承担限流熔断":       "resilience",
		"今天天气不错适合开架构评审会":   "other",
	}
	for input, want := range cases {
		if got := classify(input); got != want {
			t.Errorf("classify(%q) = %q, 期望 %q", input, got, want)
		}
	}
}

func TestTokenize(t *testing.T) {
	tokens := tokenize("缓存一致性 cache v2")
	joined := map[string]bool{}
	for _, token := range tokens {
		joined[token] = true
	}
	for _, want := range []string{"缓存", "一致", "cache", "v2"} {
		if !joined[want] {
			t.Errorf("分词结果缺少 %q: %v", want, tokens)
		}
	}
}
