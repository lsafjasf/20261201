# 20261201

Repository initialized for 20261201.

## 文档翻译校对台

上传中英文 Markdown，系统（本地 mock 模型）自动生成译文、术语表和待确认位置；支持修改术语并重新应用、逐段编辑与确认，原文和译文分段对应。所有状态保存在 `data/documents.json`，可随时复看。

### 运行

```sh
go run .          # 默认 :8080
PORT=18090 go run .
```

打开 http://localhost:8080 即可使用。

### 接口

- `GET /api/documents` 文档列表（含待确认数）
- `POST /api/documents` 上传 `{title, content}`，自动分段、翻译、提取术语
- `GET /api/documents/{id}` 文档详情（分段对照 + 术语表）
- `DELETE /api/documents/{id}` 删除
- `PUT /api/documents/{id}/segments/{segID}` 修改译文 `{translation}` 或确认 `{confirm:true}`
- `PUT /api/documents/{id}/glossary` 保存术语表 `{terms:[{source,target}]}`
- `POST /api/documents/{id}/reapply` 按当前术语表重新翻译（保留已人工修改/确认的段落）

### 结构

- `main.go` HTTP 服务与 API
- `mock.go` 本地 mock 翻译模型（分段、词典翻译、术语提取、待确认判定）
- `store.go` JSON 文件持久化
- `static/` 原生 HTML/JavaScript 前端
