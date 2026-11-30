# 表格提取审核台

面向跨页资料的表格提取与人工复核原型。项目仅使用 Go 1.24 标准库、JSON 文件、原生 HTML/CSS/JavaScript，解析结果由本地 mock 模型提供，不依赖外部服务或前端框架。

## 功能

- 跨页表格使用同一逻辑网格，重复表头按页保存为独立定位项。
- 表头与数据区的合并单元格保留锚点坐标、`rowSpan`、`colSpan` 和原始页段。
- 空白或低置信单元格标记为待确认，并进入左侧待确认区。
- 点击任意单元格按行列坐标回查原始页段，可在页面预览中高亮定位。
- 合并单元格与跨页表头分别提供结构定位按钮。
- 人工修正写入独立历史记录，重解析时按坐标回贴，不覆盖已确认值。
- 即使重解析后原坐标消失，已确认修正也会作为保留项重新出现。

## 运行

需要 Go 1.24 或更高版本。

```bash
go run . -addr :8080
```

打开 `http://localhost:8080`。首次启动会根据 `data/documents.json` 创建 `data/state.json`，后续修正和解析批次均持久化在该文件中。

可用参数：

```bash
go run . -addr :8080 -seed data/documents.json -state data/state.json
```

如需重置演示数据，停止服务后删除 `data/state.json`，再次启动即可。

## 验证

```bash
go test ./...
go vet ./...
node --check web/app.js
```

回归测试覆盖跨页表头、合并区坐标、待确认项、修正持久化、重解析保护及 HTTP 接口流程。

## 数据与接口

- `data/documents.json`：原始页段、边界框和本地 mock 解析结果。
- `data/state.json`：运行时文档快照、表格结果和修正历史。
- `internal/app/parser.go`：mock 解析器，将单元格关联到原始页段并生成合并区。
- `internal/app/service.go`：JSON 持久化、坐标查询、修正回贴和重解析。
- `web/`：原生审核界面。

主要接口：

```text
GET  /api/bootstrap
GET  /api/tables/{tableID}
GET  /api/tables/{tableID}/source?row=3&col=3
PUT  /api/tables/{tableID}/cells/{row}/{col}
POST /api/tables/{tableID}/reparse
```

API 坐标从 `0` 开始，界面以 `R1 C1` 形式从 `1` 开始显示。
