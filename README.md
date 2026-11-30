# 现场巡检响应式 Web 应用

巡检员在现场为检查点拍照、选择检查结果并填写备注；断网时数据保存在浏览器
本地，联网后逐条补报。服务端仅使用 Go 1.24 标准库，状态以 JSON 文件持久化，
前端为原生 HTML/CSS/JavaScript，模型识别使用本地 mock。

## 功能

- 检查点下拉 + 单选项 + 备注 + 多照片（移动端可直接调起相机）。
- 照片在浏览器内压缩后以 base64 内嵌，支持逐张调用本地 mock 模型识别。
- 断网可保存草稿（IndexedDB），在线/离线状态实时显示。
- 草稿与已提交记录分两个页签展示，计数徽标实时更新。
- 单条重试、一键逐条补报；恢复在线时自动 flush 草稿队列。
- 提交失败保留错误原因，成功后草稿移入“已提交”。
- 防重复：前端在途请求加锁，连点只发一次；服务端按 `clientId` 幂等，
  重放请求返回同一条记录，不会产生第二条。

## 目录结构

```
cmd/server/main.go            服务入口与检查点种子数据
internal/inspection/
  model.go                    领域模型与请求/响应结构
  store.go                    JSON 文件存储（互斥锁 + 临时文件原子写）
  mockmodel.go                本地 mock 视觉模型（确定性哈希结果）
  handler.go                  路由、JSON 辅助与入参校验
  handler_records.go          记录提交/列表、模型分析接口
  handler_test.go             幂等、校验、模型接口测试
web/                          原生前端（无框架、无构建步骤）
  index.html styles.css
  db.js                       IndexedDB 封装（drafts / records 两个仓库）
  api.js                      fetch 封装 + 离线浏览器 mock 模型兜底
  core.js photos.js form.js queue.js records.js bootstrap.js
```

## 运行

```bash
go run ./cmd/server -addr :8080 -data data/state.json -web web
```

浏览器打开 http://localhost:8080 。可选参数：`-addr` 监听地址、
`-data` JSON 状态文件路径、`-web` 静态资源目录。

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/checkpoints` | 检查点及可选项 |
| POST | `/api/records` | 提交巡检记录（按 `clientId` 幂等） |
| GET | `/api/records` | 已提交记录列表 |
| POST | `/api/analyze` | 本地 mock 模型识别；请求头 `X-Mock-Fail: fail` 可模拟失败 |

请求体上限 12 MiB；非法检查点/选项返回 400，模型注入失败返回 503。

## 离线与补报流程

1. 断网时“保存草稿”或“提交记录”都写入 IndexedDB 的 `drafts` 仓库，
   提交类草稿标记为 `failed` 并记录错误原因。
2. 恢复在线（`online` 事件）或手动点击“逐条提交全部”时，队列按顺序
   串行提交，避免并发重复。
3. 提交成功后写入 `records` 仓库并从 `drafts` 删除；失败保留在草稿页，
   可单条重试。
4. 模型识别在离线时自动切换到浏览器内的等价 mock（SHA-256 确定性结果）。

## 测试

```bash
go test ./...      # 服务端幂等、参数校验、mock 模型测试
```

前端端到端测试使用本机 Chrome + CDP 驱动（脚本位于仓库外的临时测试目录），
覆盖离线草稿、在线补报、连点防重、照片识别与失败重试场景。
