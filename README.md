# 用户反馈聚类工作台

面向日常运营的用户反馈聚类工具：导入反馈后由本地 mock 模型按主题自动分组，
展示每个主题的反馈数量、占比、情绪分布与代表原话，支持合并主题、修改组名和标记忽略。

## 技术约束

- 服务：Go 1.24 标准库 `net/http`，无任何运行时框架或第三方依赖
- 存储：单个 JSON 文件（默认 `data/workspace.json`），原子写入
- 界面：原生 HTML / CSS / JavaScript，无构建步骤、无前端框架
- 模型：`internal/mockmodel` 用本地关键词规则模拟主题聚类与情绪识别，可复现、无外部调用

## 目录结构

```
main.go                     入口，挂载 API 与静态资源
internal/model/             数据结构与视图模型
internal/mockmodel/         mock 模型：主题归类、情绪分析、代表原话打分
internal/store/             JSON 持久化与聚类业务操作（导入/改名/忽略/合并/重置）
internal/api/               net/http 路由与 JSON 接口
web/                        原生前端页面（index.html / styles.css / app.js）
```

## 运行

```bash
go run .
# 自定义参数
go run . -addr :8080 -data ./data -static ./web
```

打开 http://localhost:8080 ，点击“填入示例”可快速体验。

## 测试

```bash
go test ./...
```

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/state` | 反馈明细与主题统计视图 |
| POST | `/api/feedback/import` | 导入反馈并自动聚类，body: `{"feedback":[{"content":"...","source":"..."}]}` |
| POST | `/api/clusters/{id}/rename` | 修改主题名，body: `{"name":"新名称"}` |
| POST | `/api/clusters/{id}/ignore` | 标记/取消忽略，body: `{"ignored":true}` |
| POST | `/api/clusters/merge` | 合并主题，body: `{"targetId":"...","sourceId":"..."}` |
| POST | `/api/reset` | 清空工作台 |

## 说明

- 同一主题 key 的反馈始终归入同一分组；再次导入同主题反馈会追加到既有分组。
- 占比按反馈总数计算并保留一位小数；代表原话由 mock 置信度分数（关键词命中 + 信息量）选出。
- 忽略仅用于运营标记，不会删除反馈；合并会把源分组的反馈迁移到目标分组后删除源分组。
