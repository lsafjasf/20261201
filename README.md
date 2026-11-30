# ChurnLens 流失归因工作台

面向客户成功与运营团队的流失原因分析应用。支持多原因归因、主次因与证据展示、不可变版本历史、人工复核、版本差异比较，以及按流失时间段查看原因结构变化。

## 技术栈

- Go 1.24 标准库
- JSON 文件持久化
- 原生 HTML / CSS / JavaScript
- 本地确定性 mock 模型（无外部服务、无第三方依赖）

## 启动

```bash
go run . -addr :8080 -data ./data
```

打开 `http://localhost:8080`。

首次启动时，如果 `data/classifications.json` 不存在，服务会基于 `data/users.json` 自动生成初始历史版本。之后所有分析、人工复核都会追加版本并原子写回 JSON 文件。

## 核心能力

- 同一用户可同时归入价格、功能、服务、竞品、使用价值等多个原因。
- 每个版本展示主因、次因、置信分、原因摘要和规则/模型/人工依据。
- 重新归因时，仅当主次因结构或引擎版本变化时追加新版本，不修改历史版本。
- 运营可调整主因和次因，必须填写复核依据；调整形成 `manual` 新版本。
- 任意两个版本可比较主次因、排序、置信分及证据增删。
- 大盘按日期范围聚合，并按流失月份展示主因/次因构成趋势。
- 本地 mock 模型包含 `mock-v2` 与 `mock-v3`，规则包含 `rules-2026.10` 与 `rules-2026.11`，可复现分类变化。

## 目录

```text
main.go                     HTTP 服务与静态资源嵌入
internal/domain/            领域模型、原因目录
internal/classifier/        规则引擎、本地 mock 模型、多原因排序
internal/store/             JSON 加载、不可变版本追加、人工复核
internal/api/               用户、分析、版本差异、归因操作 API
data/users.json             样例用户与行为信号
data/classifications.json   版本化归因结论（运行时追加）
web/                        原生管理台
```

## API

```text
GET  /api/meta
GET  /api/users?from=&to=&query=&reason=
GET  /api/analytics?from=&to=
GET  /api/users/{id}
GET  /api/users/{id}/diff?from={versionId}&to={versionId}
POST /api/users/{id}/reanalyze
POST /api/users/{id}/adjust
```

重新归因请求示例：

```json
{
  "strategy": "hybrid",
  "ruleVersion": "rules-2026.11",
  "modelVersion": "mock-v3",
  "note": "季度规则校准后重新归因",
  "actor": "运营人员"
}
```

人工复核请求示例：

```json
{
  "primaryReason": "price",
  "secondaryReasons": ["feature"],
  "note": "续费沟通确认预算压力为首要因素，功能缺口保留为次因。",
  "actor": "运营人员"
}
```

## 测试

```bash
go test ./...
go vet ./...
```

样例数据中 `U-1001` 同时包含价格与功能原因；`U-1009` 包含一次人工复核版本，可直接查看主次因与证据差异。
