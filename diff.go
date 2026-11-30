package main

import (
	"fmt"
	"time"
)

// rewriteThreshold 是判定"同一行动项被改写"的最低文本重合度。
const rewriteThreshold = 0.45

// applyExtraction 将一次提取结果应用到 store：
// 按稳定 ID 匹配新旧条目，计算新增/删除/改写，
// 保护人工确认字段，冲突进入待确认列表，并保存版本快照。
func applyExtraction(st *Store, extracted []ExtractedItem, sources map[string][]int, now time.Time) (Version, []PendingConflict) {
	byID := map[string]*ActionItem{}
	for i := range st.Items {
		byID[st.Items[i].ID] = &st.Items[i]
	}

	diff := Diff{}
	var conflicts []PendingConflict
	matched := map[string]bool{}

	for _, ext := range extracted {
		src := sortedUnique(sources[ext.Key])
		id := stableID(ext.Key)
		cur, ok := byID[id]
		if !ok {
			// 精确键未命中：尝试按文本相似度匹配已有条目，命中则视为"改写"并复用原 ID。
			if prev := bestFuzzyMatch(st, ext.Key, matched); prev != nil {
				id = prev.ID
				cur = prev
				ok = true
			}
		}
		if !ok {
			item := ActionItem{
				ID:        id,
				Text:      ext.Text,
				Assignee:  ext.Assignee,
				DueDate:   ext.DueDate,
				Sources:   src,
				CreatedAt: now,
				UpdatedAt: now,
			}
			st.Items = append(st.Items, item)
			diff.Added = append(diff.Added, item)
			matched[id] = true
			continue
		}

		matched[cur.ID] = true
		rw := Rewrite{ItemID: cur.ID}

		if cur.Text != ext.Text {
			rw.Changes = append(rw.Changes, FieldChange{Field: "text", Old: cur.Text, New: ext.Text})
			cur.Text = ext.Text
		}
		applyField(cur, "assignee", cur.Assignee, ext.Assignee, cur.AssigneeConfirmed, &rw, &conflicts, st.NextVerID, now)
		applyField(cur, "dueDate", cur.DueDate, ext.DueDate, cur.DueConfirmed, &rw, &conflicts, st.NextVerID, now)

		cur.Sources = src
		cur.Removed = false
		cur.UpdatedAt = now
		if len(rw.Changes) > 0 {
			diff.Rewritten = append(diff.Rewritten, rw)
		}
	}

	// 未被本次提取命中的现存条目视为删除。
	for i := range st.Items {
		it := &st.Items[i]
		if !it.Removed && !matched[it.ID] {
			it.Removed = true
			it.UpdatedAt = now
			diff.Deleted = append(diff.Deleted, *it)
		}
	}

	ver := Version{
		ID:        st.NextVerID,
		CreatedAt: now,
		Diff:      diff,
		Items:     append([]ActionItem(nil), st.Items...),
		Conflicts: len(conflicts),
	}
	st.NextVerID++
	st.Versions = append(st.Versions, ver)
	st.Pending = append(st.Pending, conflicts...)
	return ver, conflicts
}

// applyField 处理单个字段：已人工确认且新值不同则生成冲突；
// 否则在新值非空且不同步时直接更新。
func applyField(cur *ActionItem, field, oldVal, newVal string, confirmed bool, rw *Rewrite, conflicts *[]PendingConflict, verID int, now time.Time) {
	if newVal == "" || newVal == oldVal {
		return
	}
	if confirmed {
		*conflicts = append(*conflicts, PendingConflict{
			ID:        fmt.Sprintf("pc-%d-%s-%s", verID, cur.ID, field),
			ItemID:    cur.ID,
			ItemText:  cur.Text,
			Field:     field,
			Current:   oldVal,
			Incoming:  newVal,
			VersionID: verID,
			CreatedAt: now,
		})
		return
	}
	rw.Changes = append(rw.Changes, FieldChange{Field: field, Old: oldVal, New: newVal})
	switch field {
	case "assignee":
		cur.Assignee = newVal
	case "dueDate":
		cur.DueDate = newVal
	}
}

// bestFuzzyMatch 在未匹配条目中找到与 key 最相似且超过阈值的条目。
func bestFuzzyMatch(st *Store, key string, matched map[string]bool) *ActionItem {
	var best *ActionItem
	bestScore := rewriteThreshold
	for i := range st.Items {
		it := &st.Items[i]
		if it.Removed || matched[it.ID] {
			continue
		}
		score := tokenOverlap(key, normalizeKey(it.Text))
		if score >= bestScore {
			bestScore = score
			best = it
		}
	}
	return best
}
