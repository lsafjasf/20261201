# 文件收件箱自动分类（批量归档与回滚）

一个零外部依赖的示例系统：本地 mock 模型按**文件名 + 正文**给出目录与优先级建议，
支持**批量归档、部分失败保留、失败重试、整批回滚**，每个批次拥有**稳定编号**。

- 技术栈：Go 1.24 标准库（`net/http`、`encoding/json` 等，无第三方模块）
- 持久化：单个 JSON 状态文件（原子写入：临时文件 + rename）+ 收件箱/归档实体文件
- 前端：原生 HTML / CSS / JavaScript，无框架、无构建步骤
- 模型：进程内规则打分（`internal/classifier`），无任何网络调用

## 目录结构

```
cmd/inboxd/            服务入口（-data / -web / -addr 标志）
internal/
  model/               领域模型与状态常量
  store/               JSON 状态存储（加锁、深拷贝、原子持久化）
  classifier/          本地 mock 分类器（关键词打分、冲突检测、优先级）
  archive/             收件箱/归档文件搬运、同名加后缀、确定性失败注入
  service/             应用编排：录入、建批、运行/重试、回滚
  httpapi/             JSON REST API 与静态资源托管
web/                   原生前端（index.html / styles.css / app.js）
```

## 运行

```bash
go run ./cmd/inboxd -data ./data -web ./web -addr :8080
# 然后浏览器打开 http://localhost:8080
```

其他：`make test`（含 `-race`）、`make build`、`make run`。

数据目录布局：

```
data/
  state.json           全部文档与批次状态（原子写入）
  inbox/<DOC-ID>__<文件名>
  archive/<目录>/<文件名>   同名时自动变为 名称-1.ext、名称-2.ext
```

## 分类与冲突规则

- 分类器对文件名与正文分别做关键词打分，合并后取最高分目录；无命中归入 `general`。
- **分类冲突**：文件名与正文各自指向不同目录且置信度接近时，标记 `conflict`，
  归档时不自动选边，统一转入 `review/` 目录，等待人工复核。
- **同名**：同一目录出现重名文件时，归档文件名追加数字后缀，并记录 `same_name`。
- **重复内容**：以正文 SHA-256 判定；若相同内容已有归档副本，本次项**跳过**（`skipped`）
  并保留收件箱原件，避免产生第二份归档。
- **优先级**：命中 `urgent/紧急` 等词提升为 `high`，否则取目录默认优先级。

## 批量、失败、重试与回滚

- 批次编号由持久化自增序列生成，格式 `BATCH-000001`，重试/回滚/重启后保持不变。
- 批量归档逐项处理：成功项落盘并更新状态；失败项保留在收件箱并记录原因，
  **已完成结果不受失败影响**，批次状态为 `partial`。
- **重试**只重新执行 `failed` 项，已归档/跳过/复核项不会被重复处理。
- **撤销本批次**把所有已搬运文件移回收件箱，文档状态还原；批次与处理历史保留，
  状态置为 `rolled_back` 且不可再运行（接口返回 409）。
- 失败演示：文件名包含 `__fail__` 时归档确定性返回错误（模拟 I/O 故障），
  移除该标记后重试即可成功，可在 UI 中完整体验部分失败→重试→回滚。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/health` | 健康检查 |
| GET | `/api/documents` | 文档列表（含建议目录、优先级、问题标记） |
| POST | `/api/documents` | 录入文档并立即分类，body：`{"name","body"}` |
| GET | `/api/batches` | 批次列表（新→旧） |
| POST | `/api/batches` | 建批，body：`{"documentIds":[...]}` |
| GET | `/api/batches/{id}` | 批次详情与逐项结果 |
| POST | `/api/batches/{id}/run` | 首次运行 / 重试失败项 |
| POST | `/api/batches/{id}/rollback` | 撤销本批次 |

错误码：参数问题 `400`，资源不存在 `404`，批次已关闭或无可运行项 `409`，其余 `500`。

快速体验：

```bash
curl -s -X POST localhost:8080/api/documents -d '{"name":"invoice-q4.pdf","body":"invoice payment billing urgent"}'
curl -s -X POST localhost:8080/api/batches   -d '{"documentIds":["DOC-000001"]}'
curl -s -X POST localhost:8080/api/batches/BATCH-000001/run
curl -s -X POST localhost:8080/api/batches/BATCH-000001/rollback
```

## 测试

```bash
go test ./...          # 单元 + HTTP 端到端测试
go test -race ./...    # 带竞态检测
```

覆盖点：分类打分与冲突、中文关键词、同名后缀与回滚、失败注入、
重复内容跳过、部分失败→重试→恢复→回滚、JSON 状态持久化与失败回滚、REST 错误码。
