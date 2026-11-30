package main

import (
	"sort"
	"strings"
)

type SearchResult struct {
	Query    string        `json:"query"`
	Expanded []string      `json:"expanded"`
	Groups   []PersonGroup `json:"groups"`
	Total    int           `json:"total"`
}

type PersonGroup struct {
	PersonID   string       `json:"personId"`
	PersonName string       `json:"personName"`
	Role       string       `json:"role"`
	Topics     []TopicGroup `json:"topics"`
}

type TopicGroup struct {
	Topic    string       `json:"topic"`
	Clusters []ClusterHit `json:"clusters"`
}

type ClusterHit struct {
	ID         string       `json:"id"`
	Text       string       `json:"text"`
	Stance     string       `json:"stance"`
	Topics     []string     `json:"topics"`
	DupCount   int          `json:"dupCount"`
	MergeCount int          `json:"mergeCount"`
	Members    []SegmentRef `json:"members"`
	Relations  []Relation   `json:"relations"`
}

func (s *Store) Search(query, personFilter, topicFilter string) SearchResult {
	expanded := s.analyzer.expandQuery(query)
	res := SearchResult{Query: query, Expanded: expanded}
	for _, c := range s.clusters {
		if personFilter != "" && !clusterHasPerson(c, personFilter) {
			continue
		}
		if topicFilter != "" && !containsString(c.Topics, topicFilter) {
			continue
		}
		if query != "" && !clusterMatches(c, expanded) {
			continue
		}
		res.Total++
		hit := ClusterHit{
			ID: c.ID, Text: c.Text, Stance: c.Stance, Topics: c.Topics,
			Members: c.Members,
		}
		for _, m := range c.Members {
			if m.Duplicate {
				hit.DupCount++
			}
		}
		hit.MergeCount = len(c.Members) - hit.DupCount
		hit.Relations = s.relationsFor(c.ID)
		insertHit(&res.Groups, s, c, hit, personFilter)
	}
	sort.Slice(res.Groups, func(i, j int) bool {
		return res.Groups[i].PersonName < res.Groups[j].PersonName
	})
	return res
}

func insertHit(groups *[]PersonGroup, s *Store, c *Cluster, hit ClusterHit, personFilter string) {
	// Attribute the cluster to every member's person (a merged viewpoint can
	// span interviewees); primary text owner comes first.
	seen := map[string]bool{}
	var people []string
	for _, m := range c.Members {
		if !seen[m.PersonID] {
			seen[m.PersonID] = true
			if personFilter != "" && m.PersonID != personFilter {
				continue
			}
			people = append(people, m.PersonID)
		}
	}
	for _, pid := range people {
		pg := findPersonGroup(groups, pid)
		if pg == nil {
			name, role := "", ""
			for _, iv := range s.interviews {
				if iv.Interviewee.ID == pid {
					name, role = iv.Interviewee.Name, iv.Interviewee.Role
					break
				}
			}
			*groups = append(*groups, PersonGroup{PersonID: pid, PersonName: name, Role: role})
			pg = &(*groups)[len(*groups)-1]
		}
		topics := hit.Topics
		if len(topics) == 0 {
			topics = []string{"未分类"}
		}
		for _, t := range topics {
			tg := findTopicGroup(pg, t)
			if tg == nil {
				pg.Topics = append(pg.Topics, TopicGroup{Topic: t})
				tg = &pg.Topics[len(pg.Topics)-1]
			}
			exists := false
			for _, existing := range tg.Clusters {
				if existing.ID == hit.ID {
					exists = true
					break
				}
			}
			if !exists {
				tg.Clusters = append(tg.Clusters, hit)
			}
		}
	}
}

func findPersonGroup(groups *[]PersonGroup, pid string) *PersonGroup {
	for i := range *groups {
		if (*groups)[i].PersonID == pid {
			return &(*groups)[i]
		}
	}
	return nil
}

func findTopicGroup(pg *PersonGroup, topic string) *TopicGroup {
	for i := range pg.Topics {
		if pg.Topics[i].Topic == topic {
			return &pg.Topics[i]
		}
	}
	return nil
}

func clusterMatches(c *Cluster, terms []string) bool {
	if len(terms) == 0 {
		return true
	}
	haystack := strings.ToLower(c.Text)
	for _, m := range c.Members {
		haystack += " " + strings.ToLower(m.Text)
	}
	for _, t := range terms {
		if strings.Contains(haystack, t) {
			return true
		}
	}
	return false
}

func clusterHasPerson(c *Cluster, pid string) bool {
	for _, m := range c.Members {
		if m.PersonID == pid {
			return true
		}
	}
	return false
}

func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func (s *Store) relationsFor(clusterID string) []Relation {
	var out []Relation
	for _, r := range s.relations {
		if r.A == clusterID || r.B == clusterID {
			out = append(out, r)
		}
	}
	return out
}

// ContextSegment is one transcript line with a highlight flag.
type ContextSegment struct {
	Segment
	InterviewID string `json:"interviewId"`
	Title       string `json:"title"`
	PersonName  string `json:"personName"`
	Highlight   bool   `json:"highlight"`
}

func (s *Store) Context(segmentID string, window int) []ContextSegment {
	ref, ok := s.segIndex[segmentID]
	if !ok {
		return nil
	}
	iv := s.byID[ref.InterviewID]
	if iv == nil {
		return nil
	}
	idx := -1
	for i, seg := range iv.Segments {
		if seg.ID == segmentID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil
	}
	lo := idx - window
	if lo < 0 {
		lo = 0
	}
	hi := idx + window
	if hi >= len(iv.Segments) {
		hi = len(iv.Segments) - 1
	}
	var out []ContextSegment
	for i := lo; i <= hi; i++ {
		out = append(out, ContextSegment{
			Segment:     iv.Segments[i],
			InterviewID: iv.ID,
			Title:       iv.Title,
			PersonName:  iv.Interviewee.Name,
			Highlight:   i == idx,
		})
	}
	return out
}
