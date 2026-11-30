package main

import (
	"encoding/json"
	"os"

	"learningpath/internal/domain"
)

// resetSeed writes a deterministic dataset that exercises every requirement:
// version replacement, delisting with and without a replacement, a missing
// prerequisite, a dependency cycle and a multi-version course.
func resetSeed(path string) error {
	db := domain.NewDB()

	db.Materials = map[string]domain.Material{
		"m-onboard": {
			ID: "m-onboard", Title: "公司制度与入职引导", Type: "doc",
			Tags: []string{"入职", "制度"}, Status: domain.StatusOnline, UpdatedAt: "2026-11-01T09:00:00Z",
		},
		"m-go-basics": {
			ID: "m-go-basics", Title: "Go 语言基础（v1）", Type: "video",
			Tags: []string{"go", "编程", "后端"}, Status: domain.StatusOffline,
			ReplacementID: "m-go-basics-v2", UpdatedAt: "2026-10-20T09:00:00Z",
		},
		"m-go-basics-v2": {
			ID: "m-go-basics-v2", Title: "Go 语言基础（v2）", Type: "video",
			Tags: []string{"go", "编程", "后端"}, Prerequisites: []string{"m-onboard"},
			Replaces: "m-go-basics", Status: domain.StatusOnline, UpdatedAt: "2026-11-20T09:00:00Z",
		},
		"m-http": {
			ID: "m-http", Title: "HTTP 与 net/http 实战", Type: "video",
			Tags: []string{"go", "后端", "http"}, Prerequisites: []string{"m-go-basics-v2"},
			Status: domain.StatusOnline, UpdatedAt: "2026-11-10T09:00:00Z",
		},
		"m-json": {
			ID: "m-json", Title: "JSON 文件存储实践", Type: "doc",
			Tags: []string{"go", "后端", "json"}, Prerequisites: []string{"m-go-basics-v2"},
			Status: domain.StatusOnline, UpdatedAt: "2026-11-11T09:00:00Z",
		},
		"m-old-wiki": {
			ID: "m-old-wiki", Title: "内部 Wiki 使用说明（旧）", Type: "doc",
			Tags: []string{"入职", "工具"}, Status: domain.StatusOffline,
			UpdatedAt: "2026-09-01T09:00:00Z",
		},
		"m-testing": {
			ID: "m-testing", Title: "Go 单元测试入门", Type: "doc",
			Tags: []string{"go", "测试", "后端"}, Prerequisites: []string{"m-http"},
			Status: domain.StatusOnline, UpdatedAt: "2026-11-15T09:00:00Z",
		},
		"m-project": {
			ID: "m-project", Title: "结业项目：学习路径服务", Type: "quiz",
			Tags: []string{"go", "后端", "综合"}, Prerequisites: []string{"m-json", "m-testing"},
			Status: domain.StatusOnline, UpdatedAt: "2026-11-18T09:00:00Z",
		},
		"m-cycle-a": {
			ID: "m-cycle-a", Title: "循环依赖示例 A", Type: "doc",
			Tags: []string{"示例"}, Prerequisites: []string{"m-cycle-b"},
			Status: domain.StatusOnline, UpdatedAt: "2026-11-18T09:00:00Z",
		},
		"m-cycle-b": {
			ID: "m-cycle-b", Title: "循环依赖示例 B", Type: "doc",
			Tags: []string{"示例"}, Prerequisites: []string{"m-cycle-a"},
			Status: domain.StatusOnline, UpdatedAt: "2026-11-18T09:00:00Z",
		},
	}

	db.Courses = map[string]domain.Course{
		"c-backend": {
			ID:   "c-backend",
			Name: "后端新人学习路径",
			Versions: map[string]domain.CourseVersion{
				"v1": {
					Version:     "v1",
					Note:        "初始版本，引用了旧版资料",
					MaterialIDs: []string{"m-project", "m-http", "m-onboard", "m-go-basics", "m-json", "m-testing"},
				},
				"v2": {
					Version:     "v2",
					Note:        "移除旧 Wiki，增加测试与结业项目",
					MaterialIDs: []string{"m-onboard", "m-go-basics-v2", "m-http", "m-json", "m-testing", "m-project", "m-old-wiki"},
				},
			},
		},
		"c-broken": {
			ID:   "c-broken",
			Name: "异常示例课程（人工处理）",
			Versions: map[string]domain.CourseVersion{
				"v1": {
					Version: "v1",
					Note:    "包含缺失前置与循环依赖，系统必须保留原顺序",
					MaterialIDs: []string{
						"m-onboard", "m-json", "m-ghost",
						"m-cycle-a", "m-cycle-b",
					},
				},
			},
		},
	}

	db.Learners = map[string]domain.Learner{
		"l-001": {
			ID:   "l-001",
			Name: "张小明",
			Enrollments: map[string]domain.LearnerEnrollment{
				"c-backend": {
					CourseID: "c-backend",
					Version:  "v1",
					Completions: map[string]domain.Completion{
						"m-onboard":   {MaterialID: "m-onboard", Title: "公司制度与入职引导", CompletedAt: "2026-11-25T02:00:00Z"},
						"m-go-basics": {MaterialID: "m-go-basics", Title: "Go 语言基础（v1）", CompletedAt: "2026-11-26T02:00:00Z"},
						"m-http":      {MaterialID: "m-http", Title: "HTTP 与 net/http 实战", CompletedAt: "2026-11-27T02:00:00Z"},
					},
				},
			},
		},
	}

	data, err := json.MarshalIndent(db, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
