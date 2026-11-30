# 20261201

Repository initialized for 20261201.

## 客户消息摘要面板

客服选择一段长对话后，系统通过本地 mock 模型生成三栏摘要：**客户诉求**、**已确认信息**、**待解决问题**。每栏可折叠，每条摘要可编辑，点击「来源」可定位并高亮原始消息。

### 运行

```sh
go run .            # 默认监听 :8080，数据目录 ./data
ADDR=:9090 DATA_DIR=data go run .
```

打开 http://localhost:8080 ，在左侧选择对话，点击「生成摘要」。

### 技术栈

- 后端：Go 1.24 标准库（`net/http`，1.22+ 路由模式），无第三方依赖
- 存储：JSON 文件（`data/conversations.json` 对话，`data/summaries.json` 摘要，运行时自动生成）
- 模型：本地 mock（`mock.go`，基于关键词规则的确定性抽取，记录来源消息 ID）
- 前端：原生 HTML/CSS/JavaScript（`static/`）

### API

- `GET /api/conversations` 对话列表
- `GET /api/conversations/{id}` 对话详情（含全部消息）
- `GET /api/conversations/{id}/summary` 读取摘要
- `POST /api/conversations/{id}/summary` 调用 mock 模型生成并保存摘要
- `PUT /api/conversations/{id}/summary` 保存客服编辑后的摘要
