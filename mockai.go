package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

var themePalette = map[string]string{
	"检索与知识组织": "#E96B4C",
	"推理与智能体":  "#5D6AD1",
	"科研写作与协作": "#2E9B7A",
	"多模态与评测":  "#B569B5",
	"交叉视角":    "#B7863B",
}

var themeRank = map[string]int{
	"检索与知识组织": 0,
	"推理与智能体":  1,
	"科研写作与协作": 2,
	"多模态与评测":  3,
	"交叉视角":    4,
}

// GenerateMap is a deterministic local stand-in for a model call. It groups
// selected articles by their research facets and writes a short evidence note
// for every topic-to-article edge.
func GenerateMap(articles []Article, title string) TopicMap {
	now := time.Now().UTC()
	if strings.TrimSpace(title) == "" {
		title = "AI 辅助科研的主题结构"
	}

	selectedIDs := make([]string, 0, len(articles))
	byTheme := make(map[string][]Article)
	for _, article := range articles {
		selectedIDs = append(selectedIDs, article.ID)
		if len(article.Themes) == 0 {
			byTheme["交叉视角"] = append(byTheme["交叉视角"], article)
			continue
		}
		for _, theme := range article.Themes {
			if _, ok := themePalette[theme]; !ok {
				byTheme["交叉视角"] = append(byTheme["交叉视角"], article)
				continue
			}
			byTheme[theme] = append(byTheme[theme], article)
		}
	}

	themes := make([]string, 0, len(byTheme))
	for theme := range byTheme {
		themes = append(themes, theme)
	}
	sort.Slice(themes, func(i, j int) bool {
		left, right := byTheme[themes[i]], byTheme[themes[j]]
		if len(left) == len(right) {
			return themeRank[themes[i]] < themeRank[themes[j]]
		}
		return len(left) > len(right)
	})

	maxTopics := 4
	if len(articles) <= 2 {
		maxTopics = len(articles)
	}
	if maxTopics > len(themes) {
		maxTopics = len(themes)
	}
	if maxTopics == 0 {
		maxTopics = 1
	}
	if len(themes) > maxTopics {
		baseThemes := themes[:maxTopics]
		if maxTopics > 1 {
			baseThemes = themes[:maxTopics-1]
		}
		covered := make(map[string]bool)
		for _, articleID := range articlesInThemes(byTheme, baseThemes) {
			covered[articleID] = true
		}
		leftovers := make([]Article, 0)
		for _, article := range articles {
			if !covered[article.ID] {
				leftovers = append(leftovers, article)
			}
		}
		if len(leftovers) > 0 {
			byTheme["交叉视角"] = leftovers
			themes = append(baseThemes, "交叉视角")
		} else {
			themes = themes[:maxTopics]
		}
	}

	topics := make([]Topic, 0, len(themes))
	articlePositions := make(map[string]Point, len(articles))
	for index, theme := range themes {
		group := dedupeArticles(byTheme[theme])
		if len(group) == 0 {
			continue
		}
		color := themePalette[theme]
		links := make([]TopicLink, 0, len(group))
		for articleIndex, article := range group {
			links = append(links, TopicLink{
				ArticleID:  article.ID,
				Rationale:  buildRationale(theme, article, index+articleIndex),
				Confidence: 0.82 + float64((index+articleIndex)%5)*0.03,
			})
		}
		topics = append(topics, Topic{
			ID:       fmt.Sprintf("topic-%d", index+1),
			Title:    theme,
			Summary:  buildSummary(theme, group),
			Color:    color,
			Position: topicPosition(index, len(themes)),
			Links:    links,
		})
	}

	for index, article := range articles {
		column, row := index%4, index/4
		rowWidth := min(4, len(articles))*184 + max(0, min(4, len(articles))-1)*20
		start := max(18, (900-rowWidth)/2)
		articlePositions[article.ID] = Point{
			X: float64(start + column*204),
			Y: float64(330 + row*108),
		}
	}

	return TopicMap{
		ID:                 fmt.Sprintf("map-%d", now.UnixNano()),
		Title:              title,
		SelectedArticleIDs: selectedIDs,
		Topics:             topics,
		ArticlePositions:   articlePositions,
		CreatedAt:          now,
		UpdatedAt:          now,
		Model:              "local-mock-v1",
	}
}

func topicPosition(index, count int) Point {
	gap := 20
	if count <= 2 {
		gap = 70
	} else if count == 3 {
		gap = 50
	}
	rowWidth := count*202 + max(0, count-1)*gap
	start := max(12, (900-rowWidth)/2)
	return Point{
		X: float64(start + index*(202+gap)),
		Y: 44,
	}
}

func articlesInThemes(byTheme map[string][]Article, themes []string) []string {
	seen := make(map[string]bool)
	ids := make([]string, 0)
	for _, theme := range themes {
		for _, article := range byTheme[theme] {
			if !seen[article.ID] {
				seen[article.ID] = true
				ids = append(ids, article.ID)
			}
		}
	}
	return ids
}

func dedupeArticles(articles []Article) []Article {
	seen := make(map[string]bool)
	result := make([]Article, 0, len(articles))
	for _, article := range articles {
		if !seen[article.ID] {
			seen[article.ID] = true
			result = append(result, article)
		}
	}
	return result
}

func buildRationale(theme string, article Article, variant int) string {
	keyword := "核心方法"
	if len(article.Keywords) > 0 {
		keyword = article.Keywords[0]
	}
	second := "研究证据"
	if len(article.Keywords) > 1 {
		second = article.Keywords[1]
	}
	templates := []string{
		"以「%s」为切入点，为%s提供可复用的方法路径。",
		"从「%s」与「%s」展开，构成%s下的关键实证材料。",
		"聚焦%s中的「%s」，其分析框架可支撑本主题的证据链。",
		"将「%s」落实到具体研究流程，补充%s的实践案例。",
	}
	switch variant % len(templates) {
	case 1:
		return fmt.Sprintf(templates[1], keyword, second, theme)
	case 2:
		return fmt.Sprintf(templates[2], theme, keyword)
	case 3:
		return fmt.Sprintf(templates[3], keyword, theme)
	default:
		return fmt.Sprintf(templates[0], keyword, theme)
	}
}

func buildSummary(theme string, articles []Article) string {
	keywords := make([]string, 0, 3)
	seen := make(map[string]bool)
	for _, article := range articles {
		for _, keyword := range article.Keywords {
			if !seen[keyword] && len(keywords) < 3 {
				seen[keyword] = true
				keywords = append(keywords, keyword)
			}
		}
	}
	if len(keywords) == 0 {
		keywords = append(keywords, "方法与证据")
	}
	return fmt.Sprintf("围绕%s，梳理 %d 篇资料的方法、证据与待验证问题。", strings.Join(keywords, "、"), len(articles))
}
