# 客户重复问题识别系统

识别客户重复问题：按客户、产品和未解决承诺匹配历史对话，达到阈值的相似项标记为“重复候选”，低于阈值的仅作提示。客服可合并/拆分请求，合并后保留各次原始请求，拆分恢复原关联，合并记录可查看原始消息与合并原因。

## 技术栈

- Go 1.24（仅标准库）
- JSON 文件持久化（`data/` 目录）
- 原生 HTML / JavaScript（`static/` 目录）
- 本地 mock 相似度模型（CJK 二元组 + 拉丁词元 Jaccard 相似度，见 `match.go`）

## 运行

```sh
go build -o dupapp .
./dupapp -addr :18050
```

打开 http://localhost:18050 。

## 测试

```sh
go test ./...
```

## API

- `GET /api/issues` 请求列表
- `POST /api/issues` 新建请求（返回相似匹配，含 `candidate`/`hint` 级别）
- `GET /api/issues/{id}` / `GET /api/issues/{id}/matches`
- `POST /api/merges` 合并（`primaryId`、`mergedIds`、`reason`）
- `GET /api/merges` / `GET /api/merges/{id}`（含各原始请求完整消息）
- `POST /api/merges/{id}/split` 拆分，恢复原始关联
