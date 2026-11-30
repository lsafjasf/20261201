# 本地资料检索 Web 工具

纯 Go 1.24 标准库实现的本地文档检索服务：配置资料目录后建立段落索引，
用自然语言检索文件段落，结果展示文件名、修改时间与原文行号，点击即可打开
文件；文件变化后提示索引过期并支持一键重建。模型层对接本地 mock，
全程无需外部服务或第三方依赖。

## 技术栈

- 服务端：Go 1.24 标准库（`net/http` 方法路由、`embed` 内嵌前端、`encoding/json`）
- 状态存储：本地 JSON 文件（原子写入：临时文件 + rename）
- 前端：原生 HTML / CSS / JavaScript，无框架、无构建步骤
- 模型：内置 OpenAI 兼容的 mock 服务（`POST /v1/chat/completions`），
  负责确定性的关键词提取；不可达时自动降级为本地分词并提示用户

## 目录结构

```
cmd/docsearch/        程序入口（同时启动检索服务与 mock 模型）
internal/store/       JSON 状态读写（config.json / index.json / searches.json）
internal/tokenize/    中英文混合分词与权重
internal/index/       目录扫描、段落切分、哈希、索引构建与过期检测
internal/search/      打分排序、摘要生成与关键词高亮
internal/mockllm/     mock 模型服务端与 OpenAI 兼容客户端
internal/web/         HTTP API、应用编排与内嵌静态前端
internal/web/static/  index.html / styles.css / app.js
```

## 快速开始

```bash
go run ./cmd/docsearch -addr :8080 -mock-addr 127.0.0.1:18081 -data ./data
```

浏览器打开 <http://localhost:8080>，按页面三步操作：

1. 填写服务器本地的资料目录并保存，点击「建立 / 重建索引」
2. 在检索框输入自然语言问题，查看带高亮的段落结果
3. 点击文件名打开原文（自动滚动并高亮命中行），可保存本次检索结果

命令行参数：

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-addr` | `:8080` | 检索服务监听地址 |
| `-mock-addr` | `127.0.0.1:18081` | 内置 mock 模型地址，传空则不启动 |
| `-data` | `./data` | JSON 状态文件目录 |
| `-mock-only` | `false` | 仅启动 mock 模型，便于独立部署 |

## 使用流程

- **配置与建索引**：校验目录存在后写入 `config.json`；后台构建索引，
  前端轮询进度条展示「已扫描 / 已索引」文件数。
- **自然语言检索**：mock 模型提取关键词 → 本地分词合并 → 段落打分排序
  （二元组/整词权重更高，连续短语加分，长度归一化）。
- **结果展示**：文件名、修改时间、原文起止行号、相关度与高亮摘要；
  点击文件名在弹窗内打开文件并定位到对应行。
- **结果保存**：检索结果可保存到 `searches.json`，支持再次载入和删除。
- **变更检测**：按修改时间/大小初筛、SHA-256 复核，区分新增、修改、删除，
  页面出现过期横幅并提供「立即重建」。
- **操作反馈**：所有操作均有 toast 提示、错误横幅或进度反馈。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/config` | 读取配置与索引概况 |
| PUT | `/api/config` | 保存资料目录与模型配置 |
| POST | `/api/index/build` | 后台触发索引构建/重建 |
| GET | `/api/index/progress` | 查询构建进度 |
| GET | `/api/index/stale` | 检测索引是否过期（新增/修改/删除清单） |
| GET | `/api/search?q=...` | 自然语言检索 |
| POST | `/api/searches` | 保存一次检索结果 |
| GET | `/api/searches` | 列出已保存检索 |
| DELETE | `/api/searches/{id}` | 删除保存记录 |
| GET | `/api/file?path=...` | 安全读取索引目录内的文件内容 |

模型侧 mock 接口：`POST /v1/chat/completions`（OpenAI 聊天补全格式）、
`GET /healthz`。

## 设计说明与安全

- 支持扩展名：txt/md/log/csv/json/yaml 及常见源码文件；跳过隐藏目录、
  超过 10 MiB 的文件和二进制文件（NUL 字节嗅探）。
- 段落按空行切分，保留每个段落的原始起止行号，前端据此定位。
- 文件读取被限制在索引根目录内，`..` 路径穿越返回 403。
- JSON 写入采用临时文件 + 原子 rename，避免半写状态；构建过程有互斥锁，
  重复触发返回 409 而不是并发写坏索引。
- mock 模型故障不阻断检索：客户端返回错误后自动改用本地分词，
  并在界面明确提示降级原因。

## 测试

```bash
go test ./...
go vet ./...
```

覆盖分词、段落切分、索引构建与过期检测、检索排序与 HTML 转义、
mock 模型客户端、JSON 存储生命周期，以及从配置到保存结果、
文件打开、变更检测的 HTTP 端到端集成测试。
