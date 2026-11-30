package main

import "strings"

// canonicalByName 建立「名称/同义词(小写) -> 规范标签ID」索引，
// 用于同义标签归并：任何同义词命中都映射到同一个规范标签。
func canonicalByName(db *DB) map[string]string {
	idx := make(map[string]string)
	for _, t := range db.Tags {
		idx[strings.ToLower(t.Name)] = t.ID
		for _, syn := range t.Synonyms {
			idx[strings.ToLower(syn)] = t.ID
		}
	}
	return idx
}

// resolveTagID 将任意名称/同义词归并为规范标签 ID；未命中返回空串。
func resolveTagID(db *DB, name string) string {
	return canonicalByName(db)[strings.ToLower(strings.TrimSpace(name))]
}

// mergeTags 合并标签列表：同义归并 + 去重。
// 规则：人工标签永远保留且不被覆盖；auto 标签只在文章尚无
// 同一规范标签的人工/已确认版本时加入。
func mergeTags(existing []ArticleTag, suggested []string, db *DB) []ArticleTag {
	out := append([]ArticleTag(nil), existing...)
	has := make(map[string]bool)
	for _, at := range out {
		has[at.TagID] = true
	}
	for _, raw := range suggested {
		id := resolveTagID(db, raw)
		if id == "" || has[id] {
			continue // 未识别或已存在（含同义归并后重复）
		}
		out = append(out, ArticleTag{TagID: id, Origin: "auto"})
		has[id] = true
	}
	return out
}

// tagName 辅助：取标签显示名。
func tagName(db *DB, id string) string {
	if t := findTag(db, id); t != nil {
		return t.Name
	}
	return id
}
