# 20261201

项目资料摘要系统：合并多来源资料，按目标 / 结论 / 风险 / 待确认事项分组，
相同事实去重，冲突内容并列保留来源；人工修改的段落自动锁定，
新资料只更新未锁定部分，每次变更生成版本，页面可逐段恢复历史内容。

## 运行

```sh
go run .                # 默认 :8080，数据存于 data/project.json
go run . -addr :8090 -data data/project.json
```

打开 http://localhost:8080 即可使用。首次启动会生成示例项目。

## 测试

```sh
go test ./...
```

## 结构

- `main.go` 服务入口（`-addr` / `-data` 参数）
- `model.go` 数据模型：Item / Variant / Version / Project
- `merge.go` 本地 mock 模型：分句、关键词分组、归一化去重、相似度冲突识别
- `store.go` JSON 文件存储（原子写入）与示例数据
- `server.go` HTTP API
- `static/` 原生 HTML / CSS / JavaScript 页面

## API

- `GET  /api/project` 当前摘要（按组组织）与版本列表
- `POST /api/materials` 合并新资料 `{name, text}`，返回逐条处理报告
- `POST /api/items/{id}/edit` 人工修改段落（自动锁定）
- `POST /api/items/{id}/lock` 锁定 / 解锁 `{locked}`
- `GET  /api/items/{id}/history` 段落在各版本中的内容
- `POST /api/items/{id}/restore` 恢复段落到指定版本 `{versionId}`
- `GET  /api/versions`、`GET /api/versions/{id}` 版本查询
