package store

import "freshness/internal/domain"

// seed 构造覆盖各判定分支的演示数据，日期基准为 2026-12-01。
func seed() domain.StoreFile {
	sources := []domain.Source{
		{ID: "src-oauth", Title: "OAuth 2.1 安全规范", URL: "mock://spec/oauth", Version: "v3.2", VersionTime: "2026-11-20T00:00:00Z"},
		{ID: "src-go", Title: "Go 版本发布说明", URL: "mock://release/go", Version: "v2026.11", VersionTime: "2026-11-25T00:00:00Z"},
		{ID: "src-cache", Title: "缓存失效模式白皮书", URL: "mock://paper/cache", Version: "v1.0", VersionTime: "2024-01-10T00:00:00Z"},
		{ID: "src-api", Title: "内部网关 API 手册", URL: "mock://doc/gateway", Version: "v5.0", VersionTime: "2026-10-01T00:00:00Z"},
		{ID: "src-db", Title: "数据库索引指南", URL: "mock://doc/index", Version: "v2.4", VersionTime: "2026-09-15T00:00:00Z"},
	}

	entries := []domain.Entry{
		{
			ID: "kb-001", Title: "OAuth 2.1 令牌轮换实践",
			Content:   "总结授权服务器的刷新令牌轮换与重用检测策略。",
			CreatedAt: "2026-06-01T00:00:00Z", NextReviewAt: "2027-03-01T00:00:00Z",
			CitationCount: 32,
			Sources: []domain.SourceRef{
				{SourceID: "src-oauth", Title: "OAuth 2.1 安全规范", CitedVersion: "v3.2", CitedVersionTime: "2026-11-20T00:00:00Z"},
			},
			Status: domain.StatusFresh,
		},
		{
			ID: "kb-002", Title: "Go 模块最小版本选择",
			Content:   "MVS 如何在 go.mod 图中选择每个模块的最高最小版本。",
			CreatedAt: "2026-08-10T00:00:00Z", NextReviewAt: "2026-12-10T00:00:00Z",
			CitationCount: 12,
			Sources: []domain.SourceRef{
				{SourceID: "src-go", Title: "Go 版本发布说明", CitedVersion: "v2026.11", CitedVersionTime: "2026-11-25T00:00:00Z"},
			},
			Status: domain.StatusReview,
		},
		{
			ID: "kb-003", Title: "缓存旁路与写穿透选型",
			Content:   "对比 Cache-Aside 与 Write-Through 的一致性与成本取舍。",
			CreatedAt: "2024-02-01T00:00:00Z", NextReviewAt: "2026-11-01T00:00:00Z",
			CitationCount: 2,
			Sources: []domain.SourceRef{
				{SourceID: "src-cache", Title: "缓存失效模式白皮书", CitedVersion: "v1.0", CitedVersionTime: "2024-01-10T00:00:00Z"},
			},
			Status: domain.StatusStale,
		},
		{
			ID: "kb-004", Title: "网关限流默认参数",
			Content:   "内部网关的全局限流与突发桶默认配置说明。",
			CreatedAt: "2026-05-01T00:00:00Z", NextReviewAt: "2027-01-15T00:00:00Z",
			CitationCount: 25,
			Sources: []domain.SourceRef{
				{SourceID: "src-api", Title: "内部网关 API 手册", CitedVersion: "v4.2", CitedVersionTime: "2025-12-01T00:00:00Z"},
			},
			Status: domain.StatusReview, Reopened: true,
		},
		{
			ID: "kb-005", Title: "复合索引最左前缀规则",
			Content:   "B+Tree 复合索引中最左前缀匹配的适用边界与反例。",
			CreatedAt: "2026-09-01T00:00:00Z", NextReviewAt: "2026-12-20T00:00:00Z",
			CitationCount: 1,
			Sources: []domain.SourceRef{
				{SourceID: "src-db", Title: "数据库索引指南", CitedVersion: "v2.4", CitedVersionTime: "2026-09-15T00:00:00Z"},
			},
			Manual: &domain.ManualOverride{
				Active: true, Decision: domain.ManualConfirm,
				ValidUntil: "2027-06-01T00:00:00Z", By: "reviewer@example.com",
				At: "2026-11-15T00:00:00Z", Note: "已与 DBA 复核，规则仍然成立",
			},
			Status: domain.StatusFresh,
		},
		{
			ID: "kb-006", Title: "旧版序列化兼容清单",
			Content:   "历史序列化格式的向后兼容注意事项，部分机制已弃用。",
			CreatedAt: "2025-03-01T00:00:00Z", NextReviewAt: "2027-02-01T00:00:00Z",
			CitationCount: 30,
			Sources: []domain.SourceRef{
				{SourceID: "src-go", Title: "Go 版本发布说明", CitedVersion: "v2026.11", CitedVersionTime: "2026-11-25T00:00:00Z"},
			},
			Manual: &domain.ManualOverride{
				Active: true, Decision: domain.ManualExpire,
				ValidUntil: "2027-01-01T00:00:00Z", By: "reviewer@example.com",
				At: "2026-11-10T00:00:00Z", Note: "其中弃用机制不应再用于新系统",
			},
			Status: domain.StatusStale,
		},
	}

	return domain.StoreFile{
		Rules:       domain.DefaultRules(),
		Sources:     sources,
		Entries:     entries,
		Audit:       []domain.AuditEvent{},
		NextAuditID: 1,
	}
}
