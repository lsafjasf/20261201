# 内容日历：依赖管理与延期传播

面向内容运营团队的内容日历，支持发布任务对素材、审批或同一活动内其他任务的
依赖建模，并在前置环节延期时给出后续任务的重排建议。仅使用 Go 1.24 标准库、
JSON 文件存储与原生 HTML/JavaScript，模型数据为本地 mock。

## 核心能力

- **依赖建模**：任务可声明多个前置依赖（素材 / 审批 / 同活动节点），写入时校验
  自依赖、悬空引用与环形依赖，保证依赖图始终是 DAG。
- **延期传播（只建议、不强改）**：模拟某任务延期时，按拓扑序计算每个后续任务的
  最早可执行日期（取所有前置日期的最大值），生成重排建议；**人工锁定的日期不会被
  自动覆盖**，仅在“锁定告警”中给出建议，且传播在锁定节点处按锁定日期继续。
- **跨周移动保留原始计划**：任务同时保存 `plannedDate` 与 `originalDate`，跨 ISO
  周移动时在界面标记“跨周/已移动”，原始计划始终可追溯。
- **重排体检**：一键扫描当前计划中违反依赖约束的任务、已跨周移动的任务。
- **依赖关系导出**：依赖边可筛选（按活动）和搜索，并导出为 JSON / CSV。
- **筛选与搜索**：按关键字（标题/活动/负责人/标签/编号）、类型、状态、活动、
  锁定状态和日期区间过滤，日历视图与列表视图共用同一套过滤条件。

## 运行

```bash
go run ./cmd/calendar -addr :8080 -data data/calendar.json -web web
```

首次启动若数据文件不存在，会自动写入 `internal/store/seed.go` 中的本地 mock 数据。
浏览器打开 http://localhost:8080 即可使用。

## 目录结构

```
cmd/calendar/        程序入口（HTTP 服务）
internal/model/      任务、建议、依赖边等领域模型
internal/store/      JSON 文件存储、DAG 校验、增删改与锁定/应用日期
internal/schedule/   拓扑排序、延期传播、体检扫描、依赖导出
internal/api/        net/http 路由与 JSON 接口
web/                 原生 HTML/CSS/JavaScript 前端（无框架、无构建）
data/                运行期 JSON 数据（gitignore，首次运行自动生成）
```

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/tasks` | 任务列表，支持 `q/type/status/activity/owner/locked/from/to` |
| POST | `/api/tasks` | 新建任务 |
| GET | `/api/tasks/{id}` | 任务详情 |
| PUT | `/api/tasks/{id}` | 更新任务（含依赖，服务端做 DAG 校验） |
| DELETE | `/api/tasks/{id}` | 删除任务并清理指向它的依赖 |
| POST | `/api/tasks/{id}/lock` | 人工锁定 / 解锁日期 `{locked, date}` |
| POST | `/api/tasks/apply-dates` | 批量应用日期，锁定任务自动跳过 |
| POST | `/api/schedule/preview` | 模拟延期，返回重排建议（不改数据） |
| POST | `/api/schedule/apply` | 模拟并应用全部非锁定建议 |
| GET | `/api/schedule/scan` | 体检：依赖违规、跨周移动告警 |
| GET | `/api/dependencies` | 依赖边列表，支持 `q/activity` 筛选 |
| GET | `/api/meta` | 类型、状态、活动、负责人等筛选项 |

## 关键设计说明

- **锁定语义**：任务含 `lockedDate` 时，`EffectiveDate()` 取锁定日期；传播引擎把
  锁定任务放入返回结果的 `blocked` 数组而非 `changes`，应用阶段通过
  `ApplyDates` 跳过它们，保证人工决定不被覆盖。
- **传播算法**：Kahn 拓扑排序后逐层计算 `earliest = max(前置 effectiveDate)`，
  只有当前日期早于最早可执行日期时才产生建议；菱形依赖天然取最大日期。
- **冲突标记**：建议日期与同活动其他未完成任务撞日时仅打 `conflict` 标记，
  不静默改期，由人工决定。
- **持久化**：所有写操作先更新内存状态，再以“临时文件 + rename”原子写回 JSON。

## 测试

```bash
go test ./...
```

覆盖传播链路、锁定拦截、菱形依赖取最大值、跨周检测、DAG 校验、锁定保护下的
批量应用、删除引用清理与 JSON 持久化往返。
