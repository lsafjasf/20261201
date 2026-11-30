# Citation Desk

面向研究报告的引用核查工作台。系统把正文中的每条主张与来源原文逐句对齐，区分多源互证、单一来源和事实冲突，并把失效引用、重复引用和来源版本变化纳入同一条审阅流程。

## 运行

要求 Go 1.24 或更高版本，不依赖第三方库或前端构建工具。

```bash
go run .
```

打开 <http://localhost:8080>。首次启动会从 `data/seed.json` 创建 `data/report.json`，后续所有修订均原子写回该文件。

可用环境变量：

```bash
PORT=8090 DATA_PATH=/tmp/report.json SEED_PATH=data/seed.json go run .
```

运行测试：

```bash
go test ./... -count=1
```

## 核查流程

- **多源互证**：至少两个独立来源组在原文中支持同一主张。
- **单一来源**：只有一个独立来源支持，界面建议补充第二来源。
- **事实冲突**：同一指标出现不同数值或相互矛盾的表述。
- **引用失效**：来源记录缺失或无法定位。正文标记显示为 `[?]`，并进入人工处理流程。
- **来源更新**：引用建立时的版本与当前版本不同，可一键同步版本后重新核查。
- **重复引用**：同一来源组在同一条主张中出现多次，可合并并移除重复占位符。
- **重复来源合并**：相同 `group_key` 或规范化 URL 的来源合并展示，只占用一个编号。
- **编号与回链同步**：修复或合并引用后，系统重新扫描正文引用顺序，重新编号并刷新来源清单的正文回链。
- **原文保留**：无法解析的条目不会丢弃，原始文本、失败原因和处理备注分别保存。

页面右侧的证据面板显示模型选中的原文句、匹配度、捕获版本和当前版本。点击正文引用、来源回链或待处理队列，都可以直接定位对应主张。

## 数据与模型

`data/seed.json` 是完整的演示工作区，覆盖 8 条主张、11 条来源记录和 1 条无法解析的人工项。主要字段：

- `claims[].text`：正文模板，使用 `{{citation-id}}` 标记引用位置。
- `citations[]`：引用到来源的关联、捕获版本和可选摘录。
- `sources[]`：来源原文、版本和更新说明；`group_key` 用于合并重复来源。
- `manual_entries[]`：无法解析条目的原始文本、原因与人工处理状态。

模型层位于 `internal/matcher`，是确定性的本地 mock：按中文二元词与英文词计算重合度，比较关键数值，并返回最接近的原文句及 `support` / `conflict` / `weak` 关系。不会发起任何外部模型请求。

## API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/workspace` | 获取核查后的完整工作区 |
| `POST` | `/api/verify` | 重新运行核查并写入审计记录 |
| `POST` | `/api/claims/{claimID}/repair` | 修复失效引用并重排编号 |
| `POST` | `/api/claims/{claimID}/dedupe` | 合并同一主张内的重复引用 |
| `POST` | `/api/claims/{claimID}/citations/{citationID}/sync` | 同步引用至来源当前版本 |
| `POST` | `/api/manual/{entryID}` | 保存人工备注与处理状态 |
| `POST` | `/api/sources/{sourceID}/refresh` | 更新来源版本或内容 |
| `POST` | `/api/reset` | 从 seed 恢复演示数据 |

修复引用示例：

```json
{
  "citation_id": "cit-hydrogen",
  "source_id": "src-hydrogen-council",
  "quote": "2025 年第三季度全球氢能项目投资环比增长 34%。"
}
```

## 目录

```text
main.go                  HTTP 服务与静态资源
internal/domain          数据模型
internal/store           JSON 原子读写
internal/matcher         本地 mock 证据对齐
internal/verify          分组、核查、编号与回链
internal/api             REST 接口与修订操作
web/                     原生 HTML / CSS / JavaScript
data/seed.json           可复现的演示工作区
```
