package service

import (
	"time"

	"leadscore/internal/domain"
)

func timeNow() time.Time { return time.Now().UTC() }

// mergeSources 保留来源并集：同名称同引用只保留一条。
func mergeSources(survivor, other *domain.Lead) {
	exist := map[string]bool{}
	for _, src := range survivor.Sources {
		exist[src.Name+"|"+src.Reference] = true
	}
	for _, src := range other.Sources {
		k := src.Name + "|" + src.Reference
		if exist[k] {
			continue
		}
		exist[k] = true
		survivor.Sources = append(survivor.Sources, src)
	}
}

// mergeTextFields 空白字段从被并记录补齐，避免信息丢失。
func mergeTextFields(survivor, other *domain.Lead) {
	if survivor.ContactName == "" {
		survivor.ContactName = other.ContactName
	}
	if survivor.Email == "" {
		survivor.Email = other.Email
	}
	if survivor.Phone == "" {
		survivor.Phone = other.Phone
	}
	if survivor.Company == "" {
		survivor.Company = other.Company
	}
}

// mergeAttributes 取更“丰富”的属性值：数值取大、布尔取或，文本取非空。
func mergeAttributes(a, b domain.Attributes) domain.Attributes {
	out := a
	out.CompanySize = maxInt(a.CompanySize, b.CompanySize)
	out.WebsiteVisits = maxInt(a.WebsiteVisits, b.WebsiteVisits)
	out.EmailOpens = maxInt(a.EmailOpens, b.EmailOpens)
	out.LastActivityDays = minInt(a.LastActivityDays, b.LastActivityDays)
	out.DemoRequested = a.DemoRequested || b.DemoRequested
	out.WhitepaperDownload = a.WhitepaperDownload || b.WhitepaperDownload
	if out.Industry == "" {
		out.Industry = b.Industry
	}
	if out.ContactTitle == "" {
		out.ContactTitle = b.ContactTitle
	}
	return out
}

func maxInt(a, b int) int {
	if b > a {
		return b
	}
	return a
}

func minInt(a, b int) int {
	if a == 0 {
		return b
	}
	if b == 0 {
		return a
	}
	if b < a {
		return b
	}
	return a
}
