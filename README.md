# 新人学习路径服务

按资料前置关系对新人学习路径排序的单体服务。仅使用 Go 1.24 标准库、
JSON 文件存储和原生 HTML/JavaScript，推荐模型为本地 mock，无外部依赖。

## 运行

```bash
go run ./cmd/server -seed          # 写入内置示例数据并启动
# 浏览器打开 http://localhost:8080

go run ./cmd/server -addr :9000 -data data/db.json   # 自定义参数
go test ./...                                          # 单元测试
```

## 需求与实现对照

| 需求 | 实现位置 | 说明 |
| --- | --- | --- |
| 按前置关系排序 | `internal/path/order.go` | Kahn 拓扑排序，同层按原索引稳定排序 |
| 缺失前置识别 | `internal/path/order.go` | 引用不存在的资料时报 `missing_prereq` 错误 |
| 循环依赖识别 | `internal/path/order.go` | DFS 三色标记，输出成环链路 |
| 冲突时保留原路径 | `internal/path/order.go`、`internal/service/service.go` | 存在 error 级问题时不重排，接口返回 409 并提示人工处理 |
| 版本替换 | `replaces`/`replacementId` 字段 + `resolver` | 自动跟随版本链与下架替代链，路径中合并重复版本 |
| 完成记录调整顺序不丢 | `Completions` 按资料 ID 存储 | 顺序是资料 ID 的排列，重排只改顺序不动记录 |
| 下架给出替代项 | `Service.Delist` + `internal/model/mock.go` | 有替代项自动替换；无替代项时 mock 模型按标签/类型推荐 |
| 版本切换保留已完成节点 | `Service.SwitchVersion` | 完成记录迁移到新版本，经替代链生效的标记 `carriedOver` |
| 人工处理 | `Service.ReplaceNode` | 人工替换路径中的问题节点后可重新分析 |

## HTTP 接口

- `GET  /api/materials`、`GET /api/courses`、`GET /api/learners`
- `GET  /api/courses/{courseID}/versions/{version}/path?learnerId=...`
- `POST /api/courses/{courseID}/versions/{version}/reorder`（冲突返回 409，原路径保留）
- `POST /api/courses/{courseID}/versions/{version}/replace`，body `{"oldId","newId"}`
- `POST /api/materials/{id}/delist`，body `{"replacementId"}`（留空走 mock 推荐）
- `POST /api/learners/{learnerID}/complete`，body `{"courseId","materialId"}`
- `POST /api/learners/{learnerID}/switch-version`，body `{"courseId","targetVersion"}`

## 目录结构

```
cmd/server/          入口与内置 seed 数据
internal/domain/     领域模型与 JSON 结构
internal/store/      带读写锁的 JSON 文件存储（原子写）
internal/path/       前置解析、循环检测、稳定拓扑排序
internal/model/      本地 mock 推荐模型（标签/类型打分）
internal/service/    业务编排：路径视图、重排、下架、完成、版本切换
internal/httpapi/    net/http 路由与嵌入的静态前端
```

## 示例数据

`-seed` 写入的数据覆盖全部场景：`c-backend` 含两个课程版本和旧版资料，
`c-broken` 含缺失前置与循环依赖，学员 `l-001` 带有跨版本的完成记录。
