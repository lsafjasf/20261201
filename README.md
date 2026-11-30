# Dispatch OS · 客服工单调度台

一个使用 Go 1.24 标准库、JSON 文件和原生 HTML/JavaScript 构建的工单自动分派示例。团队技能、队列容量、实时负载、分派记录与审计事件均为本地 mock。

## 运行

```bash
go run ./cmd/server
```

打开 <http://localhost:8080>。服务会把变更写回 `data/` 下的 JSON 文件；如需保留初始演示数据，建议使用临时副本：

```bash
tmp_dir="$(mktemp -d)"
cp data/*.json "$tmp_dir/"
go run ./cmd/server -data "$tmp_dir"
```

可用参数：

- `-addr :8080`：HTTP 监听地址，也可通过 `ADDR` 设置。
- `-data data`：JSON 数据目录，也可通过 `DATA_DIR` 设置。

## 分派规则

- 技能全覆盖是准入条件；缺少任一必需技能都会显示冲突并禁止分派。
- 队列必须为 `open` 且存在剩余容量；满队列和暂停队列只展示、不可静默承接。
- 综合评分同时考虑技能覆盖、容量余量和当前负载，候选卡并列展示匹配理由与冲突。
- 自动分派只选择综合评分最高的可承接团队；若当前队列已是最优，不会自动改派到更低分团队。
- 人工分派或改派必须填写原因，原因会写入不可覆盖的分派记录。
- 已解决 / 已关闭会释放队列席位；重开或恢复处理会重新校验，但不会静默自动分派。
- “模拟执行失败”开关会验证事务回滚：目标队列容量、工单归属和原分派记录均恢复到执行前，失败尝试本身作为 `rolled_back` 记录保留。

## 数据与接口

- `data/teams.json`：团队技能、队列容量、当前负载和队列状态。
- `data/tickets.json`：工单、当前承接团队与最近校验说明。
- `data/history.json`：分派尝试、回滚状态、原始快照和审计事件。

主要 HTTP 接口：

```text
GET  /api/bootstrap
GET  /api/tickets/{id}/candidates
GET  /api/tickets/{id}/history
POST /api/tickets/{id}/assign
POST /api/tickets/{id}/status
POST /api/tickets/{id}/revalidate
```

分派请求示例：

```json
{
  "mode": "manual",
  "teamId": "team-refund",
  "queueId": "queue-refund",
  "reason": "客户要求退款专员继续跟进",
  "simulateFailure": false
}
```

## 测试

```bash
go test ./...
```

测试覆盖评分排序、满容量阻断、人工理由校验、JSON 持久化、当前队列最优保护、状态变更重校验与执行失败回滚。
