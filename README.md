# 企业知识库带引用问答（Go 1.24 标准库）

纯 Go 1.24 标准库实现的企业知识库问答 Web 应用：上传 Markdown / 纯文本后可连续追问，
回答附带文件名、段落和原文片段引用，点击引用可在文档预览中定位；无依据时明确提示
信息不足，文档更新后历史引用自动标记过期。模型为本地确定性 Mock，无任何外部依赖。

## 技术约束

- 仅使用 Go 1.24 标准库（`net/http`、`encoding/json`、`embed`、`regexp` 等），无第三方模块。
- 持久化使用单个 JSON 文件（`data/kb.json`），原子写入、进程重启不丢数据。
- 前端为原生 HTML / CSS / JavaScript，通过 `embed` 打包进二进制。
- 模型为本地 Mock（`internal/model`），接口独立，可整体替换为真实模型客户端。

## 目录结构

```
main.go                     入口，embed 静态资源并启动 HTTP 服务
internal/store/             JSON 存储：文档版本、段落、会话、引用过期判定
internal/docparse/          Markdown / 纯文本切分，输出带 rune 偏移的段落
internal/model/             本地 Mock：CJK 分词、检索打分、追问改写、引用生成
internal/api/               HTTP 路由与 JSON 接口
web/                        原生前端（三栏：文档 / 对话 / 预览）
examples/                   可直接上传的示例文档
```

## 快速开始

```bash
go run . -addr :8080 -data ./data
# 浏览器打开 http://localhost:8080
```

或构建单文件二进制：

```bash
go build -o kbqa .
./kbqa -addr :8080 -data ./data
```

## 完整操作路径

1. 在左栏选择 `examples/员工手册.md`（或任意 `.md` / `.markdown` / `.txt`）并上传，
   文档被切分为带标题和字符偏移的段落。
2. 在底部输入框提问，例如「报销需要多久？」。回答按条列出依据，每条引用显示
   文件名、所属标题、段落序号、版本号和原文片段。
3. 点击任一引用，右栏打开该文档并高亮、滚动到对应段落。
4. 连续追问，例如「然后呢？？！」。模糊追问会自动继承上一个问题的检索主题。
5. 提问知识库未覆盖的内容（如「食堂午餐多少钱？」）时，回答明确提示信息不足，
   且不产生任何引用。
6. 用同名文件再次上传会生成新版本（v1 → v2）。历史回答中的旧引用立即显示
   「引用已过期」标记且不可点击；基于新版本的新回答引用正常可用。
7. 删除文档后，指向该文档的历史引用同样标记为过期。

## 引用与过期机制

- 每条引用固化 `documentId + version + paragraphId + 段落索引 + rune 字符区间`。
- 文档同名上传即版本递增并重新生成段落 ID，旧引用的版本/段落对不上当前文档，
  由 `store.Resolve` / `RefreshStaleCitations` 统一标记 `expired`。
- 字符偏移按 Unicode 码点记录，前端使用码点切片，保证中文定位准确。

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/health` | 健康检查 |
| GET | `/api/documents` | 文档列表 |
| POST | `/api/documents` | 上传/同名更新（JSON：filename、contentType、content） |
| GET | `/api/documents/{id}` | 文档详情（含原文与段落偏移） |
| DELETE | `/api/documents/{id}` | 删除文档并使相关引用过期 |
| GET | `/api/sessions` | 会话列表 |
| POST | `/api/sessions` | 创建会话并回答首个问题 |
| GET | `/api/sessions/{id}` | 会话详情（含全部消息与引用状态） |
| POST | `/api/sessions/{id}/messages` | 连续追问 |

## 测试

```bash
go test ./... -count=1
```

测试覆盖：文档解析与字符偏移、JSON 持久化与版本递增、带引用回答、模糊追问改写、
无依据提示、文档更新/删除后引用过期，以及上传→提问→定位→更新→过期的完整 HTTP 链路。
