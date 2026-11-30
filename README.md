# 资料矛盾复核台

内部资料冲突检查工作台。系统按主题配对矛盾项，保留双方原文、来源版本、更新时间和权威度；只做候选识别，不自动裁决。用户可确认冲突、合并重复项或标记误报，全部动作写入冲突时间线。关联资料升版后，已处理结论会变为“已重新打开”，旧结论与全部处理记录继续保留。

## 运行

```bash
go run ./cmd/server
```

打开 <http://localhost:8080>。首次启动会在 `data/` 下生成 `documents.json` 与 `conflicts.json` 种子数据。

可用参数：

```bash
go run ./cmd/server -addr :8080 -data ./data -web ./web
```

也可通过环境变量 `ADDR`、`DATA_DIR`、`WEB_DIR` 配置。

## 技术约束

- Go 1.24，仅使用标准库。
- JSON 文件持久化，先写临时文件再原子替换。
- 原生 HTML、CSS、JavaScript，无外部前端依赖。
- 本地确定性 Mock 模型，不发起外部请求。模型只接收文档主题与原文，输出候选配对、置信度和差异摘要。
- 来源权威度只用于展示和复核队列排序，不参与冲突判定。

## 状态流转

```text
pending ──confirm──> confirmed ─┐
   │                  merge ────┤
   │              false_positive┤
   └────────────────────────────┴──source update──> reopened
```

`reopened` 可继续执行三种人工处理。每次处理、系统检测和来源更新都会追加到 `history`，不会覆盖既有记录。

## 主要接口

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| `GET` | `/api/state` | 冲突、文档、统计与活动记录 |
| `POST` | `/api/check` | 重新运行本地 Mock 主题配对 |
| `POST` | `/api/conflicts/{id}/actions` | `confirm` / `merge` / `false_positive` |
| `POST` | `/api/documents/{id}/versions` | 追加来源版本并自动复核 |
| `GET` | `/api/health` | 健康检查 |

动作请求示例：

```json
{
  "action": "false_positive",
  "note": "两段表述可以同时成立。"
}
```

资料更新请求示例：

```json
{
  "topic": "远程办公额度",
  "source": "技术中心",
  "authority": 4,
  "text": "新的原文内容",
  "note": "修订说明"
}
```

## 验证

```bash
go test ./...
go vet ./...
```

测试覆盖人工动作留痕、来源更新触发重开、旧版本保留、服务重启后的 JSON 持久化，以及 API 输入校验。
