# 摘要工作台（本地 mock）

基于 Go 1.24 标准库 + JSON 文件 + 原生 HTML/JavaScript 的文章摘要工作台，
模型为本地确定性 mock，无任何第三方依赖。

## 运行

```bash
go run .
# 浏览器打开 http://localhost:8080
```

可选环境变量：

- `ADDR`：监听地址，默认 `:8080`
- `DATA_FILE`：JSON 数据文件路径，默认 `data/articles.json`，不存在时自动初始化

前端资源通过 `go:embed` 打包，编译后是单二进制：

```bash
go build -o summaryapp . && ./summaryapp
```

## 功能与需求映射

- **长度切换随来源变化失效**：正文保存后，每个未锁定摘要用新正文重算，
  并记录与旧版本的字符级 LCS 差异；锁定版本内容不动，标记 `stale` 过期。
- **事实与引用双重检查**：任意长度（短摘要 / 标准摘要 / 要点列表）生成、
  重算或保存编辑时，同时执行事实核查（词条覆盖 + 数字冲突）与引用覆盖统计；
  编辑过程中另有防抖的 `recheck` 接口做不保存的实时检查。
- **仅重算未锁定摘要并提示差异**：`PUT /api/article/body` 只重算未锁定版本，
  差异（新增 / 删除字数与高亮片段）挂在 `lastDiff` 上，操作日志同步记录。
- **多长度版本比较**：比较视图并排展示两个版本，并给出左 → 右的字符级差异。
- **视图切换不丢编辑状态**：每个长度的未保存草稿独立存入 `localStorage`，
  切换长度标签或顶部视图后自动恢复；输入时仅更新按钮态，不重置光标。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/article` | 获取文章与全部摘要、检查结果 |
| PUT | `/api/article/body` | 更新正文，触发未锁定摘要重算 |
| POST | `/api/summaries/{length}/regenerate` | 重算指定长度（锁定时需 `force`） |
| POST | `/api/summaries/{length}/lock` | 锁定 / 解锁版本 |
| PUT | `/api/summaries/{length}/edit` | 保存人工编辑并重跑检查 |
| POST | `/api/summaries/{length}/recheck` | 草稿实时检查，不落盘 |
| GET | `/api/compare?left=&right=` | 两个长度版本比较 |
| GET | `/api/operations` | 操作审计日志 |

`{length}` 取值：`short`、`standard`、`bullets`。

## 代码结构

```
main.go                     入口、embed 静态资源、路由装配
internal/model/             领域模型与差异类型
internal/store/             JSON 文件存储（互斥锁 + 临时文件原子写入）
internal/summary/           mock 生成器、事实/引用检查、LCS 差异、单元测试
internal/api/               HTTP handler、业务编排、HTTP 端到端测试
web/                        原生 HTML/CSS/JavaScript 前端
```

## 测试

```bash
go test ./...
```
