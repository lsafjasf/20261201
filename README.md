# 20261201

Repository initialized for 20261201.

## 资料术语消歧应用

按当前段落上下文对资料中的术语进行消歧解释。技术栈：Go 标准库 + JSON 文件存储 + 原生 HTML/JavaScript，模型为本地 mock（`mock.go`，按段落关键词对多义项打分）。

### 运行

```sh
go run .          # 默认监听 :19377，可用 ADDR=:port 覆盖
```

打开 http://localhost:19377 ，点击段落选中上下文，再点击高亮术语查看解释。

### 功能

- 术语解释结合当前段落消歧（同一术语在不同段落给出不同义项）
- 同一术语在不同项目/章节的解释分别展示定义与来源
- 编辑段落会使资料版本 +1，旧版本生成的解释标记为「已过期」
- 「固定」的解释不会被重新生成覆盖
- 切换段落时通过 `GET /api/context` 重新计算上下文

### API

- `GET /api/documents`、`GET /api/documents/{id}`
- `GET /api/context?docId=&paragraphId=` 当前段落术语与全部相关解释
- `POST /api/explain` `{docId, paragraphId, term, regenerate}`
- `POST /api/explanations/{id}/pin` `{pinned}`
- `PUT /api/paragraphs` `{docId, paragraphId, text}`（版本 +1 并标记过期）
