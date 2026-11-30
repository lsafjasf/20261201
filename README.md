# 客户跟进建议（Follow-up Suggestions）

基于最近沟通、开放待办和日历空档生成客户跟进候选动作的演示系统。销售可以在候选中决策，
采纳后创建任务并保存生成依据；不适用的候选可记录忽略原因；客户状态变化后可撤销未开始的任务。

技术栈：Go 1.24 标准库（无第三方依赖）、JSON 文件持久化、原生 HTML/JavaScript，模型与日程均为本地 mock。

## 运行

```bash
go run ./cmd/followup -addr :8080 -data data
```

浏览器打开 http://localhost:8080 即可使用。首次启动会把内嵌 mock 数据
（`internal/seed/seed.json`）复制到 `-data` 目录下的 `store.json`，之后所有变更只写该文件；
页面右上角“重置演示数据”可随时恢复初始 mock。

## 候选动作规则

引擎（`internal/engine`）对每个客户执行：

1. 最近 7 天无任何沟通 → 生成通用“跟进电话”候选，依据为规则信号。
2. 最近沟通摘要命中关键词（报价/电话/演示/上门）→ 生成对应动作，依据为沟通信号。
3. 结合日历事件与已安排任务，在未来 3 个工作日 9:00–18:00 内寻找最早空档，作为日历依据。
4. 冲突检测（候选仍保留，仅标记 `conflict` 并写明原因）：
   - 客户已流失/已成交，推进类动作不再适用；
   - 同类型存在开放待办（`not_started`/`in_progress`），避免重复创建；
   - 同类候选此前被忽略过，带出当时的忽略原因；
   - 找不到满足动作时长（30/60/120 分钟）的日历空档。

## 生命周期

- 采纳：候选转为 `accepted`，创建 `not_started` 任务并快照候选依据（沟通 + 日历信号）；
  未指定时间时自动填入最早空档，重复采纳返回 409。
- 忽略：候选转为 `dismissed` 并强制记录原因，再次生成同类候选时透出该历史。
- 撤销：仅 `not_started` 任务可撤销（`in_progress`/`done` 返回 409），撤销后任务 `canceled`，
  来源候选回退为 `dismissed` 并记录撤销原因。客户状态变更后，任务接口会返回 `revocable`
  与 `warnings`，前端高亮提示销售撤销。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/customers` / `/api/customers/{id}` | 客户列表/详情 |
| POST | `/api/customers/{id}/status` | 变更客户状态（active/paused/churned/converted） |
| GET | `/api/customers/{id}/communications` | 客户沟通记录 |
| GET | `/api/customers/{id}/tasks` | 客户任务（含可撤销标记与告警） |
| GET | `/api/calendar` | 日历事件 |
| GET | `/api/suggestions?customerId=` | 候选动作列表 |
| POST | `/api/suggestions/generate` | （重新）生成候选，body 可带 `customerId` |
| POST | `/api/suggestions/{id}/accept` | 采纳并创建任务，可带 `scheduledAt`、`note` |
| POST | `/api/suggestions/{id}/dismiss` | 忽略候选，body 必填 `reason` |
| GET | `/api/tasks` | 全部任务 |
| POST | `/api/tasks/{id}/status` | 更新任务状态 |
| POST | `/api/tasks/{id}/revoke` | 撤销未开始任务，body 必填 `reason` |
| POST | `/api/reset` | 恢复初始 mock 数据 |

## 目录结构

```
cmd/followup/          程序入口与内嵌前端（web/）
internal/models/       领域模型与状态常量
internal/seed/         内嵌 mock 数据 seed.json
internal/store/        JSON 文件存储（读写锁 + 原子写入）
internal/engine/       候选生成、空档计算、冲突判定与状态流转
internal/httpapi/      HTTP 路由与 JSON 响应
```

## 测试

```bash
go test ./...
```

测试覆盖：候选生成与依据、重复待办/客户状态/历史忽略/无空档四类冲突原因、
采纳存证与防重复、忽略原因回填、撤销保护，以及 HTTP 层端到端行为。
