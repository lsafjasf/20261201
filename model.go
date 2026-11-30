package main

import "time"

// 分组类别
const (
	GroupGoal       = "goal"       // 目标
	GroupConclusion = "conclusion" // 结论
	GroupRisk       = "risk"       // 风险
	GroupPending    = "pending"    // 待确认事项
)

var groupOrder = []string{GroupGoal, GroupConclusion, GroupRisk, GroupPending}

var groupNames = map[string]string{
	GroupGoal:       "目标",
	GroupConclusion: "结论",
	GroupRisk:       "风险",
	GroupPending:    "待确认事项",
}

// Variant 表示冲突内容的一种表述及其来源。
type Variant struct {
	Text    string   `json:"text"`
	Sources []string `json:"sources"`
}

// Item 是摘要中的一个段落。
type Item struct {
	ID       string    `json:"id"`
	Group    string    `json:"group"`
	Text     string    `json:"text"`
	Sources  []string  `json:"sources"`
	Locked   bool      `json:"locked"`
	Variants []Variant `json:"variants,omitempty"` // 冲突表述，并列保留
}

// Version 是一次完整快照，merge / edit / restore 都会生成。
type Version struct {
	ID        int       `json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	Reason    string    `json:"reason"` // seed | merge | edit | lock | restore
	Note      string    `json:"note"`
	Items     []Item    `json:"items"`
}

// Project 是顶层聚合，整体持久化到一个 JSON 文件。
type Project struct {
	Name        string    `json:"name"`
	Items       []Item    `json:"items"`
	Versions    []Version `json:"versions"`
	nextItemSeq int
	nextVerSeq  int
}

func (p *Project) newItemID() string {
	p.nextItemSeq++
	return "item-" + itoa(p.nextItemSeq)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func cloneItems(items []Item) []Item {
	out := make([]Item, len(items))
	for i, it := range items {
		out[i] = it
		out[i].Sources = append([]string(nil), it.Sources...)
		if it.Variants != nil {
			vs := make([]Variant, len(it.Variants))
			for j, v := range it.Variants {
				vs[j] = Variant{Text: v.Text, Sources: append([]string(nil), v.Sources...)}
			}
			out[i].Variants = vs
		}
	}
	return out
}

// snapshot 生成一个新版本并返回其 ID。
func (p *Project) snapshot(reason, note string) int {
	p.nextVerSeq++
	v := Version{
		ID:        p.nextVerSeq,
		CreatedAt: time.Now(),
		Reason:    reason,
		Note:      note,
		Items:     cloneItems(p.Items),
	}
	p.Versions = append(p.Versions, v)
	return v.ID
}

func (p *Project) findItem(id string) *Item {
	for i := range p.Items {
		if p.Items[i].ID == id {
			return &p.Items[i]
		}
	}
	return nil
}

func (p *Project) findVersion(id int) *Version {
	for i := range p.Versions {
		if p.Versions[i].ID == id {
			return &p.Versions[i]
		}
	}
	return nil
}
