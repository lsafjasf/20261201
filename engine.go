package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// stmtRe 解析 mock 语句，如：决定[发布窗口]: 改为每月15日发布 @日期=2026-03-10
var stmtRe = regexp.MustCompile(`^(提出|决定|调整|废止)\[([^\]]+)\]:\s*([^@]*?)(?:\s*@日期=([0-9]{4}-[0-9]{2}-[0-9]{2}))?\s*$`)

var kindMap = map[string]EventKind{
	"提出": EventProposed,
	"决定": EventDecided,
	"调整": EventAdjusted,
	"废止": EventRepealed,
}

// rebuild 是本地 mock 模型：扫描全部来源，重建决策、事件与沿革关系。
// 用户产生的依据与调整记录保留不变。
func (s *jsonStore) rebuild() {
	s.data.Decisions = nil
	s.data.Events = nil
	s.data.NextOrder = 0
	decSeq, evtSeq := 0, 0
	nextID := func(prefix string) string {
		if prefix == "dec" {
			decSeq++
			return fmt.Sprintf("dec-%04d", decSeq)
		}
		evtSeq++
		return fmt.Sprintf("evt-%04d", evtSeq)
	}

	for _, src := range s.data.Sources {
		for _, line := range strings.Split(src.Content, "\n") {
			m := stmtRe.FindStringSubmatch(strings.TrimSpace(line))
			if m == nil {
				continue
			}
			kind, topic, summary := kindMap[m[1]], strings.TrimSpace(m[2]), strings.TrimSpace(m[3])
			s.applyStatement(src, kind, topic, summary, m[4], nextID)
		}
	}
	s.mergeDateClaims()
	s.sortEvents()
}

// applyStatement 把一条语句落到决策图上，处理覆盖沿革与日期主张。
func (s *jsonStore) applyStatement(src Source, kind EventKind, topic, summary, claimDate string, nextID func(string) string) {
	dec := s.findDecisionByTopic(topic)
	if dec == nil {
		dec = &Decision{ID: nextID("dec"), Topic: topic}
		s.data.Decisions = append(s.data.Decisions, *dec)
		dec = s.findDecisionByTopic(topic)
	}

	ev := DecisionEvent{
		ID:         nextID("evt"),
		DecisionID: dec.ID,
		Kind:       kind,
		Summary:    summary,
		SourceID:   src.ID,
		Claims:     []DateClaim{},
	}
	// 日期主张：语句内显式日期优先，否则继承来源日期；两者皆无则标记缺失。
	switch {
	case claimDate != "":
		ev.Claims = append(ev.Claims, DateClaim{Date: claimDate, SourceID: src.ID, Note: "语句标注"})
		if src.Date != "" && src.Date != claimDate {
			ev.Claims = append(ev.Claims, DateClaim{Date: src.Date, SourceID: src.ID, Note: "来源日期"})
		}
	case src.Date != "":
		ev.Claims = append(ev.Claims, DateClaim{Date: src.Date, SourceID: src.ID, Note: "来源日期"})
	default:
		ev.Missing = true
	}

	switch kind {
	case EventDecided:
		// 新决定覆盖旧结论：保留旧事件于沿革链，记录覆盖关系。
		if cur := s.findEvent(dec.CurrentID); cur != nil && !dec.Repealed &&
			(cur.Kind == EventDecided || cur.Kind == EventAdjusted) {
			ev.Supersedes = cur.ID
		}
		dec.Repealed = false
		dec.CurrentID = ev.ID
	case EventAdjusted, EventProposed:
		if dec.CurrentID == "" || kind == EventAdjusted {
			dec.CurrentID = ev.ID
		}
	case EventRepealed:
		dec.Repealed = true
		dec.CurrentID = ev.ID
	}

	s.data.Events = append(s.data.Events, ev)
	dec.EventIDs = append(dec.EventIDs, ev.ID)
}

// mergeDateClaims 汇总同一事件在多个来源中的日期主张；冲突时并列保留。
func (s *jsonStore) mergeDateClaims() {
	byEvent := map[string]*DecisionEvent{}
	for i := range s.data.Events {
		byEvent[s.data.Events[i].ID] = &s.data.Events[i]
	}
	for _, src := range s.data.Sources {
		for _, line := range strings.Split(src.Content, "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, "日期[") {
				continue
			}
			// 形如：日期[发布窗口]=2026-03-12 —— 另一来源对该主题当前事件的日期主张
			body := strings.TrimPrefix(line, "日期[")
			idx := strings.Index(body, "]=")
			if idx < 0 {
				continue
			}
			topic, date := body[:idx], body[idx+2:]
			dec := s.findDecisionByTopic(topic)
			if dec == nil || date == "" {
				continue
			}
			ev, ok := byEvent[dec.CurrentID]
			if !ok {
				continue
			}
			dup := false
			for _, c := range ev.Claims {
				if c.Date == date {
					dup = true
				}
			}
			if !dup {
				ev.Claims = append(ev.Claims, DateClaim{Date: date, SourceID: src.ID, Note: "补充来源"})
				ev.Missing = false
			}
		}
	}
	for i := range s.data.Events {
		seen := map[string]bool{}
		conflict := false
		for _, c := range s.data.Events[i].Claims {
			if seen[c.Date] {
				continue
			}
			if len(seen) > 0 {
				conflict = true
			}
			seen[c.Date] = true
		}
		s.data.Events[i].DateConf = conflict
	}
}

// sortEvents 按最早日期主张排序；缺失日期的事件排在末尾并保持可修复。
func (s *jsonStore) sortEvents() {
	best := func(e DecisionEvent) string {
		if len(e.Claims) == 0 {
			return "9999-12-31"
		}
		d := e.Claims[0].Date
		for _, c := range e.Claims[1:] {
			if c.Date < d {
				d = c.Date
			}
		}
		return d
	}
	sort.SliceStable(s.data.Events, func(i, j int) bool {
		return best(s.data.Events[i]) < best(s.data.Events[j])
	})
	for i := range s.data.Events {
		s.data.Events[i].Order = i + 1
	}
	s.data.NextOrder = len(s.data.Events) + 1
}

func (s *jsonStore) findDecisionByTopic(topic string) *Decision {
	for i := range s.data.Decisions {
		if s.data.Decisions[i].Topic == topic {
			return &s.data.Decisions[i]
		}
	}
	return nil
}
