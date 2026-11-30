# Morrow · 活动筹备助理

一个可本地运行、可复核的活动筹备工作台。用户输入活动主题、日期和预算后，系统使用本地 Mock 模型生成方案，再调用 Mock 工具查询会议室、生成物料清单，并把“创建日程”保留为待确认动作。只有用户明确确认后，日程才会提交。

## 功能闭环

- 本地 Mock 模型根据主题、日期和预算生成方案、议程、目标与预算分配。
- `room_search` 从 `data/rooms.json` 检索满足人数和布局要求的会议室。
- `build_materials` 从 `data/materials.json` 生成受物料预算约束的清单。
- `calendar_create` 保持 `awaiting_confirmation`，直到用户点击“确认并创建日程”。
- 服务端强制校验确认条件，未确认或前置步骤失败时不会创建日程。
- 失败步骤显示错误与“重试此步骤”，重试成功后恢复后续确认。
- 每次运行、工具调用和审计事件都写入 JSON；刷新页面或重启服务后仍可继续。
- 执行记录展示模型与工具的输入输出、尝试次数、状态与时间，便于复核。

## 运行

需要 Go 1.24 或更高版本。项目只使用 Go 标准库、JSON 文件与原生 HTML/CSS/JavaScript。

```bash
go run ./cmd/server
```

打开 `http://localhost:8080`。

可选参数也支持同名环境变量：

```bash
go run ./cmd/server \
  -addr :8080 \
  -data data/runs.json \
  -rooms data/rooms.json \
  -materials data/materials.json
```

环境变量为 `ADDR`、`DATA_FILE`、`ROOMS_FILE`、`MATERIALS_FILE`。

## 验证

```bash
go test ./...
```

页面表单中的“演示一次工具失败”会让首次物料生成失败，用于验证：

1. 失败步骤出现错误和重试按钮；
2. 重试后恢复为待确认状态；
3. 刷新页面仍保留进度；
4. 点击确认后才创建日程；
5. 再次刷新后仍显示已创建日程。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `POST` | `/api/runs` | 创建计划并执行会议室、物料工具 |
| `GET` | `/api/runs` | 获取最近 20 条计划摘要 |
| `GET` | `/api/runs/{id}` | 获取完整计划、步骤、工具调用和审计记录 |
| `POST` | `/api/runs/{id}/confirm` | 确认并创建日程，请求体需为 `{"confirmed":true}` |
| `POST` | `/api/runs/{id}/steps/{step}/retry` | 重试失败步骤 |
| `GET` | `/api/health` | 服务状态 |

## 本地数据

- `data/rooms.json`：Mock 会议室目录。
- `data/materials.json`：Mock 物料目录。
- `data/runs.json`：运行时任务状态，首次启动自动创建；写入采用临时文件加原子替换。

模型标识为 `eventprep-local-mock-v1`。页面不加载外部字体、脚本或样式，也不会调用外部模型、会议室或日历服务。
