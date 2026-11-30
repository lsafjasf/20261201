# 发布检查台

一个基于 Go 1.24 标准库、JSON 文件和原生 HTML/JavaScript 的内容发布前检查应用。模型与规则全部在本地运行，不依赖外部服务。

## 功能

- **按文章类型选择规则版本**：新闻稿、教程、营销内容分别应用当前生效的规则版本。
- **阻断与建议分级**：阻断问题影响发布结论，建议问题单独展示。
- **人工忽略留痕**：所有忽略操作必须填写理由，操作人、时间和理由写入审计记录，可撤销忽略。
- **增量重跑**：正文或标题变化只执行正文规则，附件变化只执行附件规则；同时变化时执行两个通道。
- **解决状态保留**：检查项使用稳定指纹，重跑不会删除历史解决项；问题再次出现时会重新打开。
- **冲突优先级**：同组冲突规则按优先级裁决，并明确展示胜出规则和低优先级建议。
- **本地 Mock 模型**：`mock-signal-engine` 对标题党、推广词、画面感动词和可读性等信号做确定性分析。

## 运行

```bash
go test ./...
go run .
```

打开 <http://127.0.0.1:8080>。首次启动会读取 `data/articles.json` 创建示例稿件并执行首轮检查，检查状态写入 `data/state.json`。

可通过参数或环境变量调整路径：

```bash
go run . -addr :9000 -rules data/rules.json -state data/state.json -seed data/articles.json -web web
```

对应环境变量为 `ADDR`、`RULES_FILE`、`STATE_FILE`、`SEED_FILE`、`WEB_DIR`。

## 目录

```text
main.go
internal/contentreview/   领域模型、规则求值、Mock 模型、检查引擎、JSON 存储
internal/httpapi/         HTTP API 与静态文件服务
data/rules.json           规则版本与本地模型配置
data/articles.json        首次启动示例稿件
web/                      原生 HTML/CSS/JavaScript 界面
```

## 检查语义

检查项 ID 由“规则 ID + 作用对象”生成，因此同一问题在多次运行间保持稳定。

| 场景 | 行为 |
| --- | --- |
| 正文或标题更新 | 只求值 `channel=content` 规则 |
| 附件更新 | 只求值 `channel=attachments` 规则 |
| 文章类型切换 | 使用新类型生效版本，并重跑两个通道 |
| 问题已解决后重跑 | 保留 `resolved` 状态与历史记录 |
| 已解决但问题再次出现 | 重新打开并增加重开次数 |
| 人工忽略 | 状态改为 `ignored`，理由与操作人写入审计 |
| 冲突规则同时命中 | 按 `priority` 裁决，优先级相同则阻断规则优先 |

状态文件通过临时文件加原子重命名写入，避免检查结果写到一半。

## API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/meta` | 模型、类型、规则版本 |
| `GET` | `/api/articles` | 稿件列表与摘要 |
| `POST` | `/api/articles` | 创建稿件并首次检查 |
| `GET` | `/api/articles/{id}` | 稿件、检查项、冲突、运行与审计 |
| `PUT` | `/api/articles/{id}` | 更新稿件，自动检测受影响通道并重查 |
| `POST` | `/api/articles/{id}/reviews` | 手动指定通道或全量重查 |
| `POST` | `/api/articles/{id}/findings/{findingID}/ignore` | 带理由忽略 |
| `POST` | `/api/articles/{id}/findings/{findingID}/restore` | 撤销忽略 |
| `GET` | `/api/articles/{id}/runs` | 检查历史 |

忽略请求示例：

```json
{
  "reason": "该表述已由法务确认，可接受",
  "actor": "内容审核"
}
```

正文更新示例：

```json
{
  "title": "更新后的标题",
  "body": "更新后的正文"
}
```

服务只保存请求中出现的字段；未出现的字段保持不变。
