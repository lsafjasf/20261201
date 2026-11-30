# 品牌风格检查

支持多规则集与例外的品牌风格检查工具。技术栈：Go 标准库 + JSON 文件存储 + 原生 HTML/JavaScript，模型为本地 mock（确定性规则式建议）。

## 运行

```sh
go run .            # 默认监听 :8080，数据写入 ./data
ADDR=:9000 DATA_DIR=/tmp/data go run .
go test ./...
```

打开 http://localhost:8080 使用四个页签：检查、规则集、例外审批、影响分析。

## 功能

- **多规则集切换**：规范按渠道/受众/文章类型自动匹配，也可手动指定 `ruleSetId`。
- **冲突并列提示**：同一句命中多条规则时，该句标记 `conflict` 并并列展示全部命中。
- **采纳留痕**：编辑采纳时记录 `ruleSetId + ruleSetVersion`，规范版本可溯源。
- **影响分析**：规范更新（版本 +1）后，`GET /api/impact?ruleSetId=` 找出采纳过旧版本的已发布内容并用新版规范复查。
- **例外审批**：编辑提交例外申请，负责人批准（`approve`）后该规则在对应语境下标记为已例外；重复审批返回 409。

## API 概览

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET/POST | `/api/rulesets` | 列出 / 新建规则集 |
| PUT | `/api/rulesets/{id}` | 更新并升版 |
| GET/POST | `/api/articles` | 列出 / 新建文章 |
| POST | `/api/articles/{id}/publish` | 发布 |
| POST | `/api/articles/{id}/adopt` | 采纳提示（记录规范版本） |
| POST | `/api/check` | 按文本或文章执行检查 |
| GET/POST | `/api/exceptions` | 列出 / 申请例外 |
| POST | `/api/exceptions/{id}/review` | 负责人审批 |
| GET | `/api/impact?ruleSetId=` | 受影响已发布内容 |
