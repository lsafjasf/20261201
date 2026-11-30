// Package classifier is a local, deterministic stand-in for an ML model.
// It scores directories against keywords found in the file name and body,
// then suggests a directory and priority without any network access.
package classifier

import (
	"sort"
	"strings"

	"inbox/internal/model"
)

// Suggestion is the classifier output for one document.
type Suggestion struct {
	Dir      string
	Priority string
	Reasons  []string
	Conflict bool
	NameDir  string
	BodyDir  string
}

type rule struct {
	dir      string
	priority string
	keywords []string
}

// rules is the mock "model": ordered most-specific first is not required
// because scoring is additive, but high-priority categories list urgent
// keywords explicitly.
var rules = []rule{
	{dir: "finance", priority: model.PriorityHigh, keywords: []string{
		"invoice", "payment", "receipt", "billing", "refund", "发票", "账单", "报销", "付款",
	}},
	{dir: "legal", priority: model.PriorityHigh, keywords: []string{
		"contract", "agreement", "nda", "compliance", "lawsuit", "合同", "协议", "法务", "诉讼",
	}},
	{dir: "hr", priority: model.PriorityNormal, keywords: []string{
		"resume", "candidate", "payroll", "vacation", "onboarding", "简历", "入职", "薪资", "请假",
	}},
	{dir: "engineering", priority: model.PriorityNormal, keywords: []string{
		"bug", "release", "deploy", "architecture", "sprint", "api", "缺陷", "发布", "架构", "迭代",
	}},
	{dir: "support", priority: model.PriorityNormal, keywords: []string{
		"ticket", "customer", "complaint", "incident", "feedback", "工单", "客户", "投诉", "故障",
	}},
	{dir: "marketing", priority: model.PriorityLow, keywords: []string{
		"campaign", "newsletter", "seo", "brand", "promotion", "活动", "推广", "品牌",
	}},
}

var urgentKeywords = []string{
	"urgent", "asap", "deadline", "escalate", "紧急", "立即", "截止",
}

const defaultDir = "general"

// Classify produces a directory and priority suggestion. A conflict is raised
// when the file name and the body independently point at different,
// non-default directories with comparable confidence.
func Classify(name, body string) Suggestion {
	nameScores, nameHits := score(name)
	bodyScores, bodyHits := score(body)

	nameDir, nameConf := bestDir(nameScores)
	bodyDir, bodyConf := bestDir(bodyScores)

	combined := mergeScores(nameScores, bodyScores)
	dir, _ := bestDir(combined)
	if dir == "" {
		dir = defaultDir
	}

	reasons := buildReasons(dir, nameHits, bodyHits)
	conflict := false
	if nameDir != "" && bodyDir != "" && nameDir != bodyDir &&
		nameConf >= 1 && bodyConf >= 1 &&
		abs(nameConf-bodyConf) <= 1 {
		conflict = true
		reasons = append(reasons,
			"文件名指向 "+nameDir+"，正文指向 "+bodyDir+"，存在分类冲突")
	}

	priority := priorityFor(dir, name, body)
	return Suggestion{
		Dir:      dir,
		Priority: priority,
		Reasons:  reasons,
		Conflict: conflict,
		NameDir:  nameDir,
		BodyDir:  bodyDir,
	}
}

func score(text string) (map[string]int, map[string][]string) {
	lower := strings.ToLower(text)
	scores := map[string]int{}
	hits := map[string][]string{}
	for _, candidate := range rules {
		for _, keyword := range candidate.keywords {
			if strings.Contains(lower, strings.ToLower(keyword)) {
				scores[candidate.dir]++
				hits[candidate.dir] = append(hits[candidate.dir], keyword)
			}
		}
	}
	return scores, hits
}

func bestDir(scores map[string]int) (string, int) {
	type pair struct {
		dir   string
		score int
	}
	var ranked []pair
	for dir, score := range scores {
		ranked = append(ranked, pair{dir, score})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		return ranked[i].dir < ranked[j].dir
	})
	if len(ranked) == 0 {
		return "", 0
	}
	return ranked[0].dir, ranked[0].score
}

func mergeScores(a, b map[string]int) map[string]int {
	merged := map[string]int{}
	for dir, score := range a {
		merged[dir] += score
	}
	for dir, score := range b {
		merged[dir] += score
	}
	return merged
}

func buildReasons(dir string, nameHits, bodyHits map[string][]string) []string {
	reasons := []string{}
	if keywords := nameHits[dir]; len(keywords) > 0 {
		reasons = append(reasons, "文件名命中关键词: "+strings.Join(unique(keywords), ", "))
	}
	if keywords := bodyHits[dir]; len(keywords) > 0 {
		reasons = append(reasons, "正文命中关键词: "+strings.Join(unique(keywords), ", "))
	}
	if len(reasons) == 0 {
		reasons = append(reasons, "未命中任何关键词，归入默认目录")
	}
	return reasons
}

func priorityFor(dir, name, body string) string {
	combined := strings.ToLower(name + " " + body)
	for _, keyword := range urgentKeywords {
		if strings.Contains(combined, strings.ToLower(keyword)) {
			return model.PriorityHigh
		}
	}
	for _, candidate := range rules {
		if candidate.dir == dir {
			return candidate.priority
		}
	}
	return model.PriorityNormal
}

func unique(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, value := range in {
		if !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
