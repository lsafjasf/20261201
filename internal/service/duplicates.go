package service

import (
	"sort"

	"leadscore/internal/domain"
	"leadscore/internal/model"
)

// DuplicateGroup 是一组疑似重复的线索及命中的匹配键。
type DuplicateGroup struct {
	Reason string         `json:"reason"`
	Keys   []string       `json:"keys"`
	Leads  []*domain.Lead `json:"leads"`
}

type unionFind struct{ parent map[string]string }

func newUnionFind(ids []string) *unionFind {
	uf := &unionFind{parent: make(map[string]string, len(ids))}
	for _, id := range ids {
		uf.parent[id] = id
	}
	return uf
}

func (u *unionFind) find(x string) string {
	for u.parent[x] != x {
		u.parent[x] = u.parent[u.parent[x]]
		x = u.parent[x]
	}
	return x
}

func (u *unionFind) union(a, b string) {
	ra, rb := u.find(a), u.find(b)
	if ra != rb {
		u.parent[rb] = ra
	}
}

// FindDuplicates 仅扫描未合并线索：同归一化公司、同邮箱或同电话即视为重复。
func (s *Service) FindDuplicates() []DuplicateGroup {
	var groups []DuplicateGroup
	s.store.Read(func(db *domain.DB) {
		active := make([]*domain.Lead, 0, len(db.Leads))
		for _, l := range db.Leads {
			if l.Status == domain.StatusActive {
				active = append(active, l)
			}
		}
		ids := make([]string, len(active))
		for i, l := range active {
			ids[i] = l.ID
		}
		uf := newUnionFind(ids)
		linkByKey(uf, active, keyCompany)
		linkByKey(uf, active, keyEmail)
		linkByKey(uf, active, keyPhone)

		members := map[string][]*domain.Lead{}
		for _, l := range active {
			root := uf.find(l.ID)
			members[root] = append(members[root], l)
		}
		for _, ls := range members {
			if len(ls) < 2 {
				continue
			}
			sort.Slice(ls, func(i, j int) bool { return ls[i].ID < ls[j].ID })
			groups = append(groups, DuplicateGroup{
				Reason: "同公司/同联系人匹配",
				Keys:   matchKeys(ls),
				Leads:  ls,
			})
		}
		sort.Slice(groups, func(i, j int) bool {
			return groups[i].Leads[0].ID < groups[j].Leads[0].ID
		})
	})
	return groups
}

func keyCompany(l *domain.Lead) string {
	if n := model.NormalizeCompany(l.Company); n != "" {
		return "company:" + n
	}
	return ""
}

func keyEmail(l *domain.Lead) string {
	if n := model.NormalizeEmail(l.Email); n != "" {
		return "email:" + n
	}
	return ""
}

func keyPhone(l *domain.Lead) string {
	if n := model.NormalizePhone(l.Phone); len(n) >= 7 {
		return "phone:" + n
	}
	return ""
}

func linkByKey(uf *unionFind, leads []*domain.Lead, keyFn func(*domain.Lead) string) {
	seen := map[string]string{}
	for _, l := range leads {
		k := keyFn(l)
		if k == "" {
			continue
		}
		if first, ok := seen[k]; ok {
			uf.union(first, l.ID)
		} else {
			seen[k] = l.ID
		}
	}
}

func matchKeys(leads []*domain.Lead) []string {
	keys := []string{}
	company := map[string]bool{}
	emails := map[string]bool{}
	phones := map[string]bool{}
	for _, l := range leads {
		if c := keyCompany(l); c != "" {
			company[l.Company] = true
		}
		if e := keyEmail(l); e != "" {
			emails[l.Email] = true
		}
		if p := keyPhone(l); p != "" {
			phones[l.Phone] = true
		}
	}
	if len(company) > 0 {
		keys = append(keys, "归一化公司名相同")
	}
	if len(emails) > 0 {
		keys = append(keys, "邮箱相同")
	}
	if len(phones) > 0 {
		keys = append(keys, "电话相同")
	}
	return keys
}
