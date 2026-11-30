# ReviewLoop

一个可复核的异步代码审查 Web 服务。用户提交仓库、分支和基线后，服务端 worker 在后台完成审查；页面展示排队、处理中和已完成状态，完成后按文件和行号列出问题，可逐条接受或忽略。

实现只使用 Go 1.24 标准库、JSON 文件存储和原生 HTML/CSS/JavaScript。审查模型为本地 deterministic mock，不发起任何外部模型请求。

## 运行

需要 Go 1.24 或更高版本。

```bash
go run .
```

打开 <http://localhost:8080>。

可通过环境变量调整监听地址和数据文件：

```bash
ADDR=127.0.0.1:9000 DATA_FILE=/var/lib/reviewloop/reviews.json go run .
```

- `ADDR` 默认 `:8080`。
- `DATA_FILE` 默认 `data/reviews.json`。

任务、状态和每个问题的处理结论都会原子写入该 JSON 文件。刷新页面或重启服务后仍可继续处理；服务重启时，中断在“处理中”的任务会自动重新排队。

## 功能闭环

- 创建任务时校验仓库、分支和基线，返回可追踪的任务 ID。
- worker 异步领取任务：`queued` → `processing` → `completed`。
- 页面轮询服务端状态，并用 URL 查询参数和 `localStorage` 记住当前任务。
- 完成后按文件分组、文件内按行号排序展示问题。
- 接受或忽略结论写入 JSON；重复提交相同结论保持幂等，也可修正已有结论。
- 每次响应带有 `pending`、`accepted`、`ignored` 汇总，页面刷新后保持一致。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/health` | 健康检查 |
| `POST` | `/api/tasks` | 创建任务，返回 `202` |
| `GET` | `/api/tasks` | 按创建时间倒序列出任务 |
| `GET` | `/api/tasks/{taskID}` | 获取单个任务及问题 |
| `PATCH` | `/api/tasks/{taskID}/findings/{findingID}` | 更新问题结论 |

创建任务：

```bash
curl -X POST http://localhost:8080/api/tasks \
  -H 'Content-Type: application/json' \
  -d '{"repository":"acme/payments","branch":"feature/retry","baseline":"main"}'
```

处理问题：

```bash
curl -X PATCH \
  http://localhost:8080/api/tasks/TASK_ID/findings/FINDING_ID \
  -H 'Content-Type: application/json' \
  -d '{"decision":"accepted"}'
```

`decision` 只接受 `accepted` 或 `ignored`。JSON 请求体上限为 1 MiB。

## 验证

```bash
go test -race ./...
```

测试覆盖任务状态迁移、JSON 重新加载、逐条接受/忽略、汇总结果持久化、API 校验和静态页面服务。

## 目录

```text
main.go                 启动、嵌入静态资源、优雅关闭
internal/review         任务模型、JSON 存储、mock 和异步 worker
internal/httpapi        REST API 与页面服务
web                     原生页面、样式和脚本
data/reviews.json       运行时生成的数据（已忽略）
```
