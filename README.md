# 升级工单交接台

客服工单升级与跨人交接的演示系统。仅使用 **Go 1.24 标准库 + JSON 文件 + 原生 HTML/JavaScript**，
交接说明由本地规则模型（mock）根据对话历史生成，无任何外部模型或网络依赖。

## 运行

```bash
go run .
# 浏览器打开 http://localhost:8080
```

可选参数（也可用环境变量 `ADDR` / `DATA_FILE` / `WEB_DIR`）：

```bash
go run . -addr :8080 -data data/handover.json -web web
```

首次启动若数据文件不存在，会自动写入 4 张工单和 2 条交接记录的种子数据；删除数据文件即可重置。

## 核心流程

1. **发起升级**：客服在「工单与升级」页查看对话历史，点击「升级」，选择接收人并填写升级原因。
2. **生成交接说明**：本地 mock 模型（`internal/mockmodel`）按关键词、时限正则从对话中抽取
   交接摘要、**风险**、**客户承诺**、**下一步动作**四个部分，生成后立即落盘为 `pending` 交接记录。
3. **接收人修改**：接收人在「交接记录」页打开详情，可增删改三个列表与摘要，保存时写入修改痕迹（`revisions`）。
4. **确认接手**：确认后状态变为 `accepted` 并记录接手时间，内容锁定；再修改或重复接手返回 `409`。
5. **筛选**：支持按状态、接收人、工单号、关键词（覆盖主题/客户/风险/承诺/动作全文）组合筛选。

页面右上角可切换模拟身份，身份仅记录在修改与接手的操作日志中（保存在浏览器 `localStorage`）。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/tickets` | 工单列表（含对话历史） |
| GET | `/api/tickets/{id}` | 工单详情 |
| POST | `/api/tickets/{id}/escalate` | 升级并由 mock 模型生成交接说明 |
| GET | `/api/handovers` | 交接记录列表，支持 `status/toAgent/ticketId/q` 筛选 |
| GET | `/api/handovers/{id}` | 交接详情（含修改时间线） |
| PUT | `/api/handovers/{id}` | 接收人修改交接说明（仅 `pending`） |
| POST | `/api/handovers/{id}/accept` | 确认接手并锁定内容 |
| GET | `/api/meta` | 接收人、状态等元数据 |

## 目录结构

```
main.go                     入口：静态资源 + API 服务 + 种子初始化
internal/store/             JSON 文件存储（互斥锁 + 原子落盘）、类型与种子数据
internal/mockmodel/         本地规则模型：对话分句、关键词/时限抽取
internal/api/               HTTP 路由、参数校验与交接状态机
web/                        原生 HTML/CSS/JS，无框架、无构建步骤
data/                       运行期 JSON 数据（首次运行自动生成，已 gitignore）
```

## 测试

```bash
go test ./...
```
