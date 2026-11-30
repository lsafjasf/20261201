# 制度文件对照工具

选择两份制度文本，按条款展示**相同、新增、删除、表述变化**四类对照结果；
AI 为每组变化生成简短说明，点击说明可定位并高亮对应条款。

技术栈全部保持原生：Go 1.24 标准库实现 HTTP 接口，JSON 文件持久化，
HTML/CSS/原生 JavaScript 实现页面，模型对接本地 mock（兼容 Chat Completions 协议，可替换真实模型）。

## 快速开始

```bash
go run .
# 打开 http://localhost:8080
```

首次启动会自动写入 `samples/` 中的两份示例制度（2023 版 / 2025 版考勤制度），
直接在页面选择后点击「开始对照」即可体验完整流程。

### 启动参数

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-addr` | `:8080` | HTTP 监听地址 |
| `-data` | `data` | JSON 数据目录（文档与对照结果分文件存储） |
| `-model-endpoint` | 空 | 模型服务地址；为空时使用进程内本地 mock |

```bash
# 通过进程内 HTTP mock 走网络调用（与真实模型同一套客户端代码）
go run . -model-endpoint http://localhost:8080/v1/chat/completions

# 对接外部模型服务（OpenAI 兼容的 /chat/completions）
go run . -model-endpoint http://model-host:9000/v1/chat/completions
```

模型端点不可达或返回异常时，客户端自动回退本地 mock，保证离线可用。

## 页面操作

1. 在「选择制度文本」中分别选择旧版与新版制度（支持粘贴正文或上传 `.txt/.md` 新建文档）。
2. 点击「开始对照」，页面按条款顺序展示对照表格，文字级增删以红/绿高亮标注。
3. 顶部统计条与筛选按钮可按相同 / 表述变化 / 新增 / 删除过滤。
4. 上方 AI 说明卡片按变化分组展示摘要与详细说明；点击卡片即定位并高亮对应条款，
   同时展开该组涉及的条款编号明细。

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/documents` | 文档列表 |
| `POST` | `/api/documents` | 新建文档（自动拆分条款） |
| `GET` | `/api/documents/{id}` | 文档详情 |
| `GET` | `/api/comparisons` | 对照记录列表 |
| `POST` | `/api/comparisons` | 创建对照并生成全部 AI 说明 |
| `GET` | `/api/comparisons/{id}` | 对照详情 |
| `POST` | `/api/comparisons/{id}/groups/{gid}/explain` | 重新生成某组说明 |
| `POST` | `/v1/chat/completions` | 本地 mock 模型（Chat Completions 协议） |

## 对照与分组规则

- 条款拆分：识别 `第X条`、`一、`、`1.` 三类条号；条号前的文件标题等导语存入 `preamble`，不参与对照。
- 条款对齐：条号匹配优先，同文本精确匹配次之，字符二元组 Jaccard 相似度兜底，整体用 LCS 动态规划求最优序列。
- 类型判定：文本一致为相同；仅旧版存在为删除；仅新版存在为新增；同条号文本不同为表述变化；
  同文本条号变化为条款移动。
- 变化分组：连续的同类型变化条款合并为一组，每组生成一条 AI 说明；相同条款不分组。
- 文字高亮：表述变化条款再做一次字符级 LCS，输出新增/删除片段供前端渲染。

## 目录结构

```
.
├── main.go                 # 入口：embed 静态资源与示例、组装路由
├── internal/
│   ├── store/              # JSON 文件存储（原子写入）与数据模型
│   ├── diff/               # 条款拆分、LCS 对齐、字符级差异片段
│   ├── model/              # mock 说明生成、模型客户端、mock HTTP 服务
│   ├── api/                # net/http 接口处理
│   └── seed/               # 首次启动写入示例文档
├── web/                    # 原生 HTML/CSS/JS（embed 进二进制）
├── samples/                # 两份示例制度文本
└── data/                   # 运行时 JSON 数据（git 忽略内容文件）
```

## 测试

```bash
go test ./...
```

覆盖条款拆分、四类变化对齐、字符级片段、JSON 持久化、mock 说明生成与完整 HTTP 流程。
