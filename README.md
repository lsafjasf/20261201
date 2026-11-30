# SIFT 研读台 · 主题地图

一个零依赖的研究主题地图工作台。用户从文献库选择一组资料后，本地 Mock 模型生成主题节点及“主题—文章”关联；地图支持拖动节点、合并主题和删除错误关联。

## 运行

需要 Go 1.24 或更高版本。

```bash
go run .
```

打开 <http://localhost:8080>。可通过 `PORT` 和 `RESEARCHMAP_DATA` 修改端口及地图数据文件位置：

```bash
PORT=9000 RESEARCHMAP_DATA=/tmp/research-maps.json go run .
```

首次启动且地图文件为空时，会使用前 10 篇示例资料生成一张可编辑的演示地图。

## 功能

- 在左侧按标题、主题、关键词搜索并勾选资料，一键生成主题地图。
- 画布用 SVG 绘制主题与文章的关联线；主题节点和资料节点都可拖动，坐标自动保存。
- 点击主题查看支撑文章、关联依据和关联度，支持删除单条错误关联。
- 将任一主题合并到另一个主题；资料与依据保留，重复关联自动去重。
- 自动排列节点、导出当前地图及资料为 JSON。
- 地图和布局持久化到 JSON 文件，不使用数据库或第三方库。

## 数据与 API

- `data/articles.json`：内置资料库。
- `data/maps.json`：运行时地图数据，原子写入。
- `POST /api/maps/generate`：根据 `articleIds` 生成主题地图。
- `PUT /api/maps/{id}/layout`：保存主题与资料节点坐标。
- `POST /api/maps/{id}/merge`：合并 `sourceId` 到 `targetId`。
- `DELETE /api/maps/{id}/topics/{topicId}/links/{articleId}`：删除错误关联。

## 测试

```bash
go test ./...
```
