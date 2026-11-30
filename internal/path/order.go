package path

import (
	"fmt"

	"learningpath/internal/domain"
)

// Analysis is the raw result of analyzing a course version's material list.
type Analysis struct {
	OrderedIDs []string          // safe order, or original order when Conflict
	Effective  map[string]string // referenced id -> material id actually used
	Issues     []domain.Issue
	Conflict   bool
}

type resolver struct {
	mats      map[string]domain.Material
	replaces  map[string]string // old id -> newest online material replacing it
	effective map[string]string // referenced id -> material id actually used
	issues    []domain.Issue
}

// Analyze validates ids and returns a prerequisite-respecting order.
// When blocking issues (missing prerequisite, cycle) are found the original
// order is retained and Conflict is set so a human can resolve it.
func Analyze(mats map[string]domain.Material, ids []string) *Analysis {
	r := &resolver{
		mats:      mats,
		replaces:  map[string]string{},
		effective: map[string]string{},
	}
	for _, m := range mats {
		if m.Replaces != "" && m.Status == domain.StatusOnline {
			r.replaces[m.Replaces] = m.ID
		}
	}

	// Resolve every referenced id to an effective material id.
	effectiveList := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		eff := r.resolve(id)
		if eff == "" {
			continue // missing material already reported
		}
		if seen[eff] {
			continue // multiple old versions collapsing onto one new material
		}
		seen[eff] = true
		effectiveList = append(effectiveList, eff)
	}

	index := map[string]int{}
	for i, id := range effectiveList {
		index[id] = i
	}

	edges := r.buildEdges(effectiveList, index)

	cycles := detectCycles(effectiveList, edges)
	for _, cyc := range cycles {
		r.add(domain.Issue{
			Kind:     domain.KindCycle,
			Severity: domain.SeverityError,
			Message:  fmt.Sprintf("检测到循环依赖: %s", joinCycle(cyc)),
		})
	}

	conflict := false
	for _, is := range r.issues {
		if is.Severity == domain.SeverityError {
			conflict = true
			break
		}
	}

	ordered := append([]string(nil), ids...)
	if !conflict {
		ordered = topoSort(effectiveList, index, edges)
	}

	return &Analysis{
		OrderedIDs: ordered,
		Effective:  r.effective,
		Issues:     r.issues,
		Conflict:   conflict,
	}
}

// resolve follows version replacements and delisting chains.
// It returns the effective material id, or "" when the id is unknown.
func (r *resolver) resolve(id string) string {
	if eff, ok := r.effective[id]; ok {
		return eff
	}
	visited := map[string]bool{}
	cur := id
	for {
		if visited[cur] {
			r.add(domain.Issue{
				Kind:       domain.KindCycle,
				Severity:   domain.SeverityError,
				MaterialID: id,
				RefID:      cur,
				Message:    fmt.Sprintf("资料 %s 的替代链存在循环", id),
			})
			return ""
		}
		visited[cur] = true

		mat, ok := r.mats[cur]
		if !ok {
			r.add(domain.Issue{
				Kind:       domain.KindMissingPrereq,
				Severity:   domain.SeverityError,
				MaterialID: id,
				RefID:      cur,
				Message:    fmt.Sprintf("资料 %s 不存在于资料库（缺失前置或已被删除）", cur),
			})
			return ""
		}

		switch {
		case mat.Status == domain.StatusOffline && mat.ReplacementID != "":
			r.add(domain.Issue{
				Kind:       domain.KindOffline,
				Severity:   domain.SeverityWarning,
				MaterialID: cur,
				RefID:      mat.ReplacementID,
				Message:    fmt.Sprintf("资料 %s 已下架，使用替代项 %s", cur, mat.ReplacementID),
			})
			cur = mat.ReplacementID
		case mat.Status == domain.StatusOffline:
			r.add(domain.Issue{
				Kind:       domain.KindOffline,
				Severity:   domain.SeverityWarning,
				MaterialID: cur,
				Message:    fmt.Sprintf("资料 %s 已下架且未配置替代项，需要人工处理", cur),
			})
			r.effective[id] = cur
			return cur
		case r.replaces[cur] != "":
			next := r.replaces[cur]
			r.add(domain.Issue{
				Kind:       domain.KindReplaced,
				Severity:   domain.SeverityWarning,
				MaterialID: cur,
				RefID:      next,
				Message:    fmt.Sprintf("资料 %s 存在新版本 %s，自动替换", cur, next),
			})
			cur = next
		default:
			r.effective[id] = cur
			return cur
		}
	}
}

// buildEdges turns prerequisite declarations into edges between path nodes.
func (r *resolver) buildEdges(nodes []string, index map[string]int) map[string][]string {
	edges := map[string][]string{}
	for _, node := range nodes {
		mat := r.mats[node]
		for _, prereq := range mat.Prerequisites {
			eff := r.resolve(prereq)
			if eff == "" {
				continue // missing prerequisite already reported as an error
			}
			if _, ok := index[eff]; !ok {
				r.add(domain.Issue{
					Kind:       domain.KindOffPathPrereq,
					Severity:   domain.SeverityWarning,
					MaterialID: node,
					RefID:      eff,
					Message:    fmt.Sprintf("资料 %s 的前置 %s 不在当前课程中", node, eff),
				})
				continue
			}
			edges[node] = append(edges[node], eff)
		}
	}
	return edges
}

func (r *resolver) add(is domain.Issue) {
	for _, existing := range r.issues {
		if existing.Kind == is.Kind && existing.MaterialID == is.MaterialID && existing.RefID == is.RefID {
			return
		}
	}
	r.issues = append(r.issues, is)
}

// detectCycles returns the cycles found in the prerequisite graph.
func detectCycles(nodes []string, edges map[string][]string) [][]string {
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := map[string]int{}
	var stack []string
	var cycles [][]string

	var visit func(string)
	visit = func(node string) {
		color[node] = gray
		stack = append(stack, node)
		for _, next := range edges[node] {
			switch color[next] {
			case white:
				visit(next)
			case gray:
				for i, n := range stack {
					if n == next {
						cyc := append([]string(nil), stack[i:]...)
						cycles = append(cycles, append(cyc, next))
						break
					}
				}
			}
		}
		stack = stack[:len(stack)-1]
		color[node] = black
	}

	for _, node := range nodes {
		if color[node] == white {
			visit(node)
		}
	}
	return cycles
}

// topoSort runs Kahn's algorithm; ties break by original index for stability.
func topoSort(nodes []string, index map[string]int, edges map[string][]string) []string {
	indegree := map[string]int{}
	dependents := map[string][]string{}
	for _, node := range nodes {
		indegree[node] = 0
	}
	for node, prereqs := range edges {
		indegree[node] = len(prereqs)
		for _, prereq := range prereqs {
			dependents[prereq] = append(dependents[prereq], node)
		}
	}

	ready := make([]string, 0)
	for _, node := range nodes {
		if indegree[node] == 0 {
			ready = append(ready, node)
		}
	}

	result := make([]string, 0, len(nodes))
	for len(ready) > 0 {
		// pick the node with the smallest original index
		pick := 0
		for i := 1; i < len(ready); i++ {
			if index[ready[i]] < index[ready[pick]] {
				pick = i
			}
		}
		node := ready[pick]
		ready = append(ready[:pick], ready[pick+1:]...)
		result = append(result, node)

		for _, dependent := range dependents[node] {
			indegree[dependent]--
			if indegree[dependent] == 0 {
				ready = append(ready, dependent)
			}
		}
	}
	return result
}

func joinCycle(cyc []string) string {
	out := ""
	for i, id := range cyc {
		if i > 0 {
			out += " -> "
		}
		out += id
	}
	return out
}
