# 折页 · 社媒文案工作台

一个使用 Go 1.24 标准库、JSON 文件和原生 HTML/JavaScript 实现的本地社媒文案工作台。模型为本地确定性 mock，不发起外部 AI 请求。

## 启动

```bash
go run . -addr :8080
```

打开 <http://localhost:8080>。首次启动时如果 `data/campaigns.json` 为空，会自动生成一个演示项目。

可用参数：

```bash
go run . -addr :9000 -data data -web web -seed-demo=true
```

## 核心行为

- 固定生成小红书、微博、微信公众号三条变体，分别使用“通勤场景 / 参数核验 / 顾虑回应”三个角度。
- 每个渠道按自己的规则版本检查字符长度、链接策略、链接数量和禁用表述。
- 跨变体检查要求渠道、角度和核心主张均不重复，并对高度相似文案给出告警。
- 保存改写时只修改目标渠道的内容和校验结果；共享事实与其他渠道保持不变。
- 更新带修订号校验，冲突时返回 `409`，避免旧页面覆盖新内容。
- 每个渠道记录生成时使用的规则版本。规则历史可查看变更说明，并可按版本导出 JSON。

## 数据与规则

- `data/campaigns.json`：项目、共享事实、渠道变体与校验结果。
- `data/rules.json`：不可变的规则版本列表与当前生效版本。

新增规则时，在 `versions` 中追加一个完整版本（含三个渠道），再将 `activeVersion` 指向新版本。已有变体仍保留其生成时版本；改写时也使用该版本的约束，因此历史内容不会被静默套用新规则。

## API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/bootstrap` | 项目摘要、当前规则和历史 |
| `GET` | `/api/campaigns` | 项目列表 |
| `POST` | `/api/campaigns` | 创建项目并生成三条变体 |
| `GET` | `/api/campaigns/{id}` | 读取完整项目 |
| `PATCH` | `/api/campaigns/{id}/channels/{channel}` | 独立改写一个渠道 |
| `GET` | `/api/rules` | 当前规则与历史摘要 |
| `GET` | `/api/rules/{version}` | 指定规则版本 |
| `GET` | `/api/rules/{version}/export` | 导出指定规则版本 JSON |

## 验证

```bash
go test ./...
go vet ./...
node --check web/app.js
```

测试覆盖渠道长度、链接与禁用表述校验，角度重复和文案相似度检查，单渠道更新隔离，修订号冲突，JSON 持久化以及规则导出。
