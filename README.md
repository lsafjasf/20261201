# 20261201

Repository initialized for 20261201.

## 销售账户简报

Go 标准库服务（无第三方依赖），JSON 文件持久化，原生 HTML/JavaScript 前端，本地 mock 模型生成摘要。

### 运行

```sh
go run .            # 默认 :8080
PORT=8090 go run .  # 指定端口
```

打开 http://localhost:8080 ，选择客户后点击「生成简报」。

### 功能

- 选择客户后整合历史商机、联系记录、未完成任务，生成一页账户摘要
- 每条摘要标注来源（商机 / 联系 / 任务 + 来源 ID），点击来源可定位原始记录
- 结论可人工编辑（重新生成时保留人工修改）
- 重点条目可收藏（★），收藏与编辑持久化到 `data.json`

### API

- `GET /api/accounts` 客户列表
- `GET /api/accounts/{id}/context` 客户上下文（商机/联系/任务）
- `GET /api/accounts/{id}/brief` 已生成的简报
- `POST /api/accounts/{id}/brief/generate` 生成/重新生成简报
- `PUT /api/accounts/{id}/brief/conclusion` 编辑结论
- `POST /api/accounts/{id}/brief/pin` 收藏/取消收藏条目 `{ "itemId": "..." }`
