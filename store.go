package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

type Interviewee struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

type Segment struct {
	ID      string `json:"id"`
	Time    string `json:"time"`
	Speaker string `json:"speaker"`
	Text    string `json:"text"`
}

type Interview struct {
	ID          string      `json:"id"`
	Title       string      `json:"title"`
	Date        string      `json:"date"`
	Language    string      `json:"language"`
	Interviewee Interviewee `json:"interviewee"`
	Segments    []Segment   `json:"segments"`
}

// SegmentRef points to one segment inside an interview.
type SegmentRef struct {
	SegmentID   string `json:"segmentId"`
	InterviewID string `json:"interviewId"`
	PersonID    string `json:"personId"`
	PersonName  string `json:"personName"`
	Time        string `json:"time"`
	Text        string `json:"text"`
	Duplicate   bool   `json:"duplicate"`
}

// Cluster is a merged viewpoint: exact duplicates and cross-language
// paraphrases of the same stance on the same concepts.
type Cluster struct {
	ID       string       `json:"id"`
	Text     string       `json:"text"`
	Topics   []string     `json:"topics"`
	Stance   string       `json:"stance"`
	Concepts []string     `json:"concepts"`
	Members  []SegmentRef `json:"members"`
}

// Relation links two clusters on a shared topic as agree/conflict.
type Relation struct {
	Topic   string `json:"topic"`
	Kind    string `json:"kind"` // "agree" | "conflict"
	A       string `json:"a"`
	B       string `json:"b"`
	APeople string `json:"aPeople"`
	BPeople string `json:"bPeople"`
	AStance string `json:"aStance"`
	BStance string `json:"bStance"`
}

type Store struct {
	analyzer    *Analyzer
	interviews  []Interview
	byID        map[string]*Interview
	segIndex    map[string]SegmentRef
	clusters    []*Cluster
	clusterByID map[string]*Cluster
	relations   []Relation
}

func LoadStore(dir string) (*Store, error) {
	s := &Store{
		analyzer:    NewAnalyzer(),
		byID:        map[string]*Interview{},
		segIndex:    map[string]SegmentRef{},
		clusterByID: map[string]*Cluster{},
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		var payload struct {
			Interviews []Interview `json:"interviews"`
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			return nil, fmt.Errorf("parse %s: %w", f, err)
		}
		for i := range payload.Interviews {
			iv := payload.Interviews[i]
			s.interviews = append(s.interviews, iv)
		}
	}
	for i := range s.interviews {
		s.byID[s.interviews[i].ID] = &s.interviews[i]
	}
	s.build()
	return s, nil
}

func (s *Store) build() {
	byHash := map[string]*Cluster{}
	bySig := map[string]*Cluster{}
	for _, iv := range s.interviews {
		for _, seg := range iv.Segments {
			if seg.Speaker != "interviewee" {
				continue
			}
			ref := SegmentRef{
				SegmentID:   seg.ID,
				InterviewID: iv.ID,
				PersonID:    iv.Interviewee.ID,
				PersonName:  iv.Interviewee.Name,
				Time:        seg.Time,
				Text:        seg.Text,
			}
			s.segIndex[seg.ID] = ref
			hash := textHash(seg.Text)
			if c, ok := byHash[hash]; ok {
				ref.Duplicate = true
				c.Members = append(c.Members, ref)
				continue
			}
			cluster := &Cluster{
				Text:     seg.Text,
				Topics:   s.analyzer.topics(seg.Text),
				Stance:   s.analyzer.stance(seg.Text),
				Concepts: s.analyzer.concepts(seg.Text),
			}
			byHash[hash] = cluster
			if sig := s.analyzer.conceptSignature(seg.Text); sig != "" {
				if existing, ok := bySig[sig]; ok {
					// Cross-language paraphrase merge.
					existing.Members = append(existing.Members, ref)
					existing.Topics = unionStrings(existing.Topics, cluster.Topics)
					byHash[hash] = existing
					continue
				}
				bySig[sig] = cluster
			}
			cluster.Members = append(cluster.Members, ref)
			s.clusters = append(s.clusters, cluster)
		}
	}
	for i, c := range s.clusters {
		c.ID = fmt.Sprintf("c-%03d", i+1)
		s.clusterByID[c.ID] = c
	}
	s.buildRelations()
}

func (s *Store) buildRelations() {
	byTopic := map[string][]*Cluster{}
	for _, c := range s.clusters {
		for _, t := range c.Topics {
			byTopic[t] = append(byTopic[t], c)
		}
	}
	for topic, clusters := range byTopic {
		for i := 0; i < len(clusters); i++ {
			for j := i + 1; j < len(clusters); j++ {
				a, b := clusters[i], clusters[j]
				if a.Stance == "neutral" || b.Stance == "neutral" {
					continue
				}
				kind := ""
				switch {
				case a.Stance == b.Stance && a.Stance != "mixed":
					kind = "agree"
				case a.Stance != b.Stance:
					kind = "conflict"
				}
				if kind == "" {
					continue
				}
				s.relations = append(s.relations, Relation{
					Topic: topic, Kind: kind,
					A: a.ID, B: b.ID,
					APeople: peopleNames(a), BPeople: peopleNames(b),
					AStance: a.Stance, BStance: b.Stance,
				})
			}
		}
	}
	sort.Slice(s.relations, func(i, j int) bool {
		if s.relations[i].Topic != s.relations[j].Topic {
			return s.relations[i].Topic < s.relations[j].Topic
		}
		return s.relations[i].Kind < s.relations[j].Kind
	})
}

func peopleNames(c *Cluster) string {
	seen := map[string]bool{}
	var names []string
	for _, m := range c.Members {
		if !seen[m.PersonName] {
			seen[m.PersonName] = true
			names = append(names, m.PersonName)
		}
	}
	sort.Strings(names)
	return joinComma(names)
}

func joinComma(items []string) string {
	out := ""
	for i, s := range items {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}

func unionStrings(a, b []string) []string {
	set := map[string]bool{}
	for _, x := range a {
		set[x] = true
	}
	for _, x := range b {
		set[x] = true
	}
	out := make([]string, 0, len(set))
	for x := range set {
		out = append(out, x)
	}
	sort.Strings(out)
	return out
}
