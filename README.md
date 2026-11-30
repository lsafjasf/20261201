# 引证 · 来源报告工作台

一个带来源编号、编辑整理和 Markdown 往返能力的报告工具。后端只使用 Go 1.24 标准库，数据保存在 JSON 文件中；前端使用原生 HTML、CSS 和 JavaScript，无构建步骤。模型接口由本地 `local-mock-v1` 提供。

## 运行

```bash
go run .
```

默认地址为 `http://localhost:8080`，数据文件为 `data/reports.json`。可通过环境变量覆盖：

```bash
ADDR=:9000 REPORT_DATA=/tmp/reports.json go run .
```

首次启动会写入两份演示报告。运行测试：

```bash
go test ./...
go vet ./...
```

## 核心规则

- 正文使用 `[1]`、`[1][2]` 或 `[1, 2]` 引用来源，编号按正文中首次出现的顺序排列。
- 编辑段落、调整顺序或合并来源后，保存会重写正文编号和来源编号，使其始终一致。
- 同一编号的重复引用会收敛；正文不再引用的孤立来源会被删除。
- 正文引用了不存在的编号时，会保留该编号并生成 `⚠️ 缺失来源` 占位，而不是静默丢弃。
- 合并来源会合并引用和可用元数据，再按正文顺序重新编号。
- 导出前会先保存并整理，因此下载的 Markdown 与当前正文、编号、来源一致。

## Markdown 往返

导出文件包含报告标题、带段落标记的正文和编号来源区。缺失来源会在来源区使用醒目标记：

```markdown
# 报告标题

<!-- paragraph:p1 -->
正文引用 [1]，缺失引用 [2]。

## 来源

### 1. 来源标题
- URL: https://example.com/source
- 作者: 作者名
- 访问日期: 2026-12-01

### 2. ⚠️ 缺失来源
- 状态: 缺失（正文引用了该编号，但未登记来源）
```

导入时支持上述导出格式，也兼容不带段落标记和 frontmatter 的普通 Markdown。导入后会重新执行同一套一致性整理。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/health` | 健康检查与 mock 模型名称 |
| `GET` | `/api/reports` | 报告列表 |
| `POST` | `/api/reports` | 新建报告 |
| `GET` | `/api/reports/{id}` | 获取报告 |
| `PUT` | `/api/reports/{id}` | 保存并整理报告 |
| `DELETE` | `/api/reports/{id}` | 删除报告 |
| `POST` | `/api/reports/{id}/merge` | 合并来源，body 为 `{"keep":1,"numbers":[1,2]}` |
| `GET` | `/api/reports/{id}/export` | 下载 Markdown |
| `POST` | `/api/import` | 导入 Markdown 原文或 `{"markdown":"..."}` |
| `POST` | `/api/mock/rewrite` | 本地 mock 文本整理，保留引用编号 |

## 目录

- `internal/report`：数据模型、引用规范化、来源合并和 Markdown 编解码。
- `internal/store`：JSON 文件存储与原子写入。
- `internal/api`：标准库 HTTP 路由。
- `internal/mock`：确定性本地模型。
- `web`：原生前端，通过 `go:embed` 编入二进制。
