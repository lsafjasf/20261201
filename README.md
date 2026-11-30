# 资料自动打标签

处理标签体系冲突的自动打标签系统。技术栈：Go 1.24 标准库 + JSON 文件存储 + 原生 HTML/JavaScript，模型为本地 mock（关键词匹配，确定性输出）。

## 运行

```sh
go run . -addr :8080
# 打开 http://localhost:8080
```

测试：`go test ./...`

## 功能

- **批量导入**：mock 模型按主题、对象、来源三个维度给出候选标签；同义标签自动归并到规范标签，且不覆盖人工标签。
- **重跑**：只更新未确认的自动标签，人工与已确认标签不动；每次运行的标签差异（新增/移除/跳过）记录在运行历史中。
- **标签体系**：管理员维护规范标签与同义词（维度：theme/object/source），同义词或重名冲突会被拒绝。
- **标签迁移**：旧标签 → 新标签生成映射，预览受影响文章后再应用；人工标签不参与迁移，重复应用会报错。

## API 概览

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET/POST | `/api/tags` | 标签列表 / 新建标签 |
| PUT/DELETE | `/api/tags/{id}` | 更新 / 删除标签 |
| GET | `/api/articles` | 文章列表（含标签体系） |
| POST | `/api/articles/import` | 批量导入并自动打标 |
| POST | `/api/articles/{id}/tags` | 人工加标签（支持同义词） |
| POST | `/api/articles/{id}/confirm` | 确认/取消确认标签 |
| DELETE | `/api/articles/{id}/tags/{tagId}` | 移除文章标签 |
| POST | `/api/rerun` | 重跑（仅未确认内容） |
| GET | `/api/runs` | 运行历史（含每次差异） |
| POST | `/api/migrations/preview` | 生成迁移映射并列出受影响文章 |
| POST | `/api/migrations/{id}/apply` | 应用迁移 |

数据持久化在 `data/db.json`。
