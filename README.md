# 投诉归因分析

一个零外部依赖的客户投诉归因工作台。导入投诉后，本地 mock AI 会把反馈归入产品、流程、环境三类，聚类成可运营的主题，并展示代表案例。运营人员可以按时间筛选、调整分类、合并相似主题、追加备注。

## 运行

需要 Go 1.24 或更高版本。

```bash
go run .
```

打开 <http://localhost:8080>。首次启动会在 `data/store.json` 写入一组跨 90 天的示例投诉，方便直接体验完整流程。

可以用环境变量覆盖监听地址和数据文件：

```bash
ADDR=:9000 DATA_PATH=/tmp/complaints.json go run .
```

运行测试：

```bash
go test ./...
```

## 核心流程

1. 点击右上角“导入投诉”，上传 CSV、JSON、TXT 文件，或直接粘贴多条文本。
2. 服务端解析记录，本地 mock 模型按关键词和上下文完成产品、流程、环境归因，并形成主题。
3. 时间筛选支持近 7 天、近 30 天、近 90 天和任意自定义日期范围，统计与代表案例会随范围重新计算。
4. 打开主题详情可以修改名称与归因分类；分类调整会同步更新该主题下所有投诉的统计归属。
5. 使用卡片选择框批量选择同分类主题，再合并为一个主题。案例、关键词和备注都会保留。
6. 主题详情中可以添加运营备注，所有变更即时写入 `data/store.json`。

## 导入格式

CSV 推荐表头：

```csv
客户,渠道,投诉内容,时间
张女士,电话,收到的商品外包装破损且缺少配件,2026-11-28 10:20
李先生,在线客服,退款申请提交一周仍未处理,2026-11-29 14:05
```

也支持：

- JSON：投诉对象数组，或 `{"complaints": [...]}`。
- JSON 字段：`customer`/`客户`、`channel`/`渠道`、`content`/`投诉内容`、`occurred_at`/`时间`。
- TXT：每行一条投诉。
- 未提供时间时使用导入时间；未提供客户或渠道时使用“匿名客户”和“导入”。

页面内可以直接下载 CSV 模板：`/api/import-template`。

## 技术说明

- 后端仅使用 Go 标准库：`net/http`、`encoding/json`、`encoding/csv` 等。
- 前端为原生 HTML、CSS、JavaScript，无构建步骤和第三方资源。
- 本地 mock 归因位于 `mock_ai.go`，通过分类上下文、主题关键词和命中权重打分。
- 数据以 JSON 文件持久化，写入时采用临时文件替换，避免半写状态。
- 单次最多导入 500 条，前端文件限制约 1 MB。

主要接口：

```text
GET   /api/dashboard?range=30d
GET   /api/dashboard?range=custom&from=2026-11-01&to=2026-11-30
GET   /api/topics/{id}?range=30d
POST  /api/imports
PATCH /api/topics/{id}
POST  /api/topics/merge
POST  /api/topics/{id}/notes
GET   /api/import-template
```
