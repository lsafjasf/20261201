# 访谈观点检索系统

面向多人、多主题访谈记录的检索与观点分析工具。Go 1.24 标准库后端 + JSON 文件存储 + 原生 HTML/JavaScript 前端，分析模型为本地 mock（关键词/同义词启发式，可替换为真实模型）。

## 功能

- **去重**：相同片段按规范化哈希合并，重复引用标记为"重复片段"。
- **跨语言同义归并**：内置中英同义词表（如 远程办公 / remote work / work from home），概念集合与立场一致的片段归并为同一观点簇。
- **主题与立场**：按关键词词表分类主题（远程办公、加班文化、AI 工具、薪酬福利、职业发展、团队协作），并检测 支持/反对/混合/中立 立场。
- **观点关系**：同一主题下立场相同的观点簇标记"一致"，不同立场标记"冲突"。
- **分组展示**：检索结果按受访者 → 主题分组。
- **上下文追溯**：任意摘录可查看所在访谈的前后完整对话。
- **临时对比表**：摘录可加入页面底部对比表（sessionStorage 暂存），支持移除、清空、查看上下文。
- **全文搜索**：查询经同义词表扩展，中文 query 可命中英文片段，反之亦然。

## 运行

```sh
go build -o interview-insight .
./interview-insight -addr :8080 -data data -static static
```

打开 http://localhost:8080 。

## API

| 端点 | 说明 |
| --- | --- |
| `GET /api/search?q=&person=&topic=` | 全文搜索，按受访者/主题分组返回观点簇 |
| `GET /api/meta` | 受访者、主题、统计信息 |
| `GET /api/context?segment=<id>&window=3` | 片段所在访谈的上下文 |
| `GET /api/relations?topic=` | 观点一致/冲突关系 |
| `GET /api/cluster?id=` | 单个观点簇详情 |

## 数据

`data/*.json` 中每个文件包含 `interviews` 数组；访谈含 `interviewee` 与 `segments`（`speaker` 为 `interviewee` 的片段才参与观点分析）。新增访谈只需放入新的 JSON 文件并重启服务。

## 结构

- `main.go` — HTTP 服务与 API 路由
- `model.go` — 本地 mock 分析器（同义词、主题、立场、查询扩展）
- `store.go` — 数据加载、去重、观点簇与关系构建
- `search.go` — 搜索、分组、上下文
- `static/` — 前端（`index.html`、`app.js`、`tray.js`、`style.css`）
