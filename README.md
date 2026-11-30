# Markdown 文档版本对比（docdiff）

选择两份 Markdown 文档后，页面并排展示原文与变更段落，由本地 mock 模型生成新增、删除、语义修改摘要；点击摘要可跳转到对应段落，并可将摘要保存为审核备注。

技术范围严格限定为 **Go 1.24 标准库 + JSON 文件 + 原生 HTML/JavaScript**，无任何第三方依赖，模型只接本地 mock。

## 功能闭环

1. 浏览器选择旧版 / 新版两份 `.md` 文件并提交。
2. 后端按 Markdown 块（标题、段落、列表项、围栏代码块）切分，用 LCS 做精确对齐，再以 rune 二元语法 Jaccard 相似度（阈值 0.45）把未配对段落识别为语义修改，其余归类为新增 / 删除 / 未变化。
3. 页面双栏并排渲染所有段落行，按类型配色。
4. 本地 mock 模型为每个变更行生成确定性摘要，按新增 / 删除 / 语义修改三组展示。
5. 点击摘要（或备注里的跳转链接）平滑滚动并高亮对应段落行。
6. 选中摘要后可填写审核意见，保存到服务器 `data/notes.json`，支持按会话查询和删除。

## 目录结构

```
cmd/docdiff/            程序入口
internal/markdown/      Markdown 分块
internal/diff/          LCS 对齐 + 相似度分类
internal/model/         模型接口、确定性 mock、回环 HTTP 客户端与 mock 端点
internal/notes/         审核备注 JSON 文件存储
internal/server/        HTTP 路由与处理器（web/ 为原生前端，go:embed 打包）
examples/               可手动验证的 v1.md / v2.md
data/notes.json         运行后生成的备注文件
```

## 运行

```bash
go run ./cmd/docdiff
# 打开 http://127.0.0.1:8080
```

环境变量（均有默认值）：

- `PORT`：监听端口，默认 `8080`
- `DATA_DIR`：备注 JSON 目录，默认 `data`
- `MODEL_BASE_URL`：不设置时使用进程内 mock；设置后通过 OpenAI 风格的
  `POST /v1/chat/completions` 调用模型，**只允许回环地址**，例如
  `MODEL_BASE_URL=http://127.0.0.1:8080/mock-model`
- `MODEL_NAME`：HTTP 模式上报的模型名，默认 `local-mock-diff-summary-v1`

同进程自带本地 mock 端点 `POST /mock-model/v1/chat/completions`，仅监听本机。
配置公网地址（如 `https://api.example.com`）会在启动时直接报错，拨号层也会
二次拦截非回环连接，文档内容不会离开本机。

## HTTP 接口

- `POST /api/compare`：multipart 表单字段 `old`、`new`，返回对齐后的段落行
- `POST /api/summarize`：JSON 入参变更行列表，返回 mock 模型摘要
- `GET /api/notes?sessionId=...`：查询备注（可选会话过滤）
- `POST /api/notes`：新增备注
- `DELETE /api/notes/{id}`：删除备注
- `GET /` 与 `GET /static/*`：内嵌的前端页面与静态资源

## 测试

```bash
go test ./...
go vet ./...
```

测试覆盖分块规则、diff 分类与相似度、mock 确定性与回环限制、备注持久化，
以及上传 → 对比 → 摘要 → 备注增删查的端到端 HTTP 流程。
