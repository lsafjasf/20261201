# 章序 · 长文提纲工作台

一个可完整走通“原文输入 → 生成三级提纲 → 编辑结构 → 保存文章版本”的本地工作台。后端仅使用 Go 1.24 标准库，数据持久化到 JSON 文件，前端为原生 HTML/CSS/JavaScript，提纲模型使用本地 mock。

## 功能

- 粘贴长文后生成三级提纲，每个节点包含标题与核心观点。
- 在页面内直接修改文章标题或任意层级节点标题，失焦后自动同步草稿。
- 拖动左侧把手调整同层级节点顺序，拖到节点上半区/下半区分别表示前插/后插。
- 删除任意节点及其子节点，至少保留一个一级节点。
- 自动记录生成、改名、排序、删除与保存操作，刷新页面后历史仍在。
- 将当前草稿保存为不可变版本，并在右侧回看历史版本快照。
- 最近文章列表支持在多个提纲草稿之间切换。
- 桌面三栏工作台与移动端单栏布局，均使用原生响应式样式。

首次启动会生成一篇示例文章，便于直接体验完整流程；点击“载入示例”也可从原文重新生成。

## 运行

```bash
go run .
```

打开 <http://localhost:8080>。

可用环境变量：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `PORT` | `8080` | HTTP 监听端口 |
| `OUTLINE_DATA_FILE` | `data/store.json` | JSON 数据文件路径 |

例如：

```bash
PORT=9000 OUTLINE_DATA_FILE=/tmp/outline.json go run .
```

## 数据与接口

`data/store.json` 保存文章原文、当前草稿、版本快照和修改历史。写入时先写临时文件再原子替换，避免进程中断留下半截 JSON。

```text
GET    /api/health
GET    /api/sample
GET    /api/articles
POST   /api/articles
GET    /api/articles/{id}
PATCH  /api/articles/{id}/draft
POST   /api/articles/{id}/versions
```

- `PATCH /draft` 同步标题、提纲树和本次操作记录。
- `POST /versions` 将当前标题与提纲固化成一个新版本，并写入保存历史。
- 三级结构、节点数量、标题长度与核心观点长度均由服务端再次校验。

## 项目结构

```text
main.go          服务启动与优雅关闭
server.go        HTTP 路由、JSON 请求响应
model.go         文章、提纲、版本与历史模型
store.go         JSON 持久化、校验、版本保存
mock.go          Mock 三级提纲生成
seed.go          初始示例文章
web/             原生前端页面、样式与交互
*_test.go        模型、存储与 HTTP 闭环测试
```

## 校验

```bash
go test ./...
go vet ./...
node --check web/app.js
```
