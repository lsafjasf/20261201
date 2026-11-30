# 简历审核：版本化与并发确认

技术栈仅使用 Go 1.24 标准库、JSON 文件与原生 HTML/JavaScript，简历解析由本地
mock 模型完成（`internal/parser`），无任何外部依赖。

## 运行

```bash
go run ./cmd/server -addr :8080 -data data
```

首次启动且数据目录为空时，会自动写入一名含两版简历的示例候选人。浏览器打开
`http://localhost:8080/` 即可使用。

## 能力对照

- 版本化：每次上传经 mock 解析生成一个 `ResumeVersion` 快照，保留原始内容、来源
  标识、解析器与逐字段值；新版按姓名对齐同一人，只有发生变化的字段会更新当前值、
  来源版本并回到“待确认”状态，未变化字段保持原审核状态。
- 并发确认：每个字段带单调递增的 `rev`。审核请求必须携带读取时的 `expected_rev`，
  不一致即返回 `409`，写入被拒绝并生成 `ConflictRecord`，后写不会覆盖先写。
- 逐字段操作：采纳（accept）、拒绝（reject）、回退（rollback，按审计记录恢复历史
  值与来源版本），全部写入统一审计流，记录操作前后的值、来源、审核人、rev 与说明。
- 并排比较：前端“版本并排比较”页可任选两版，逐字段高亮差异。
- 存储安全：每位候选人一个 JSON 文件，`flock` 排他/共享锁 + 临时文件原子重命名，
  保证跨进程并发不丢写（见 `internal/store`）。

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/candidates` | 候选人列表（含版本数、未解决冲突数） |
| POST | `/api/candidates` | 由首版简历创建候选人 |
| GET | `/api/candidates/{id}` | 聚合详情：版本、字段状态、冲突、审计 |
| POST | `/api/candidates/{id}/versions` | 上传新版并逐字段对齐 |
| POST | `/api/candidates/{id}/decisions` | 逐字段采纳/拒绝（带 `expected_rev`） |
| POST | `/api/candidates/{id}/rollback` | 按审计记录回退字段 |

决策请求示例：

```json
{"field":"email","action":"accept","reviewer":"reviewer-a","expected_rev":2}
```

并发冲突响应（HTTP 409）：

```json
{"error":"字段 email 已被其他审核人更新（rev 2 -> 3）",
 "conflict":{"field":"email","attempted_by":"reviewer-b","expected_rev":2,"current_rev":3}}
```

## 简历输入格式

mock 解析器支持两种输入：

- JSON 对象，如 `{"姓名":"张伟","邮箱":"..."}`；
- 纯文本，每行 `字段名: 值`（支持中英文标签与全角冒号）。

姓名为必填，缺失或与既有候选人姓名不一致时上传会被拒绝。

## 目录结构

```
cmd/server          程序入口与种子数据
internal/model      领域模型与状态常量
internal/parser     本地 mock 解析模型
internal/store      JSON 文件存储（flock + 原子写）
internal/service    版本对齐、决策、冲突、回退与审计规则
internal/server     net/http 路由与 embed 静态资源
internal/server/web 原生 HTML/CSS/JS 前端
```

## 测试

```bash
go test ./... -race
```

覆盖版本对齐、来源保留、乐观锁 409、回退审计以及 30 协程并发更新无丢失。
