# 报价跟进系统

根据报价有效期自动生成联系提醒与跟进草稿，维护发送状态与失败恢复。
技术栈：Go 1.24 标准库 + JSON 文件存储 + 原生 HTML/JavaScript，
模型与邮件接口均为本地 mock（`mock.go`），可替换为真实实现。

## 运行

```sh
go run .            # 默认 :8080，PORT=8089 go run . 可改端口
```

打开 http://localhost:8080 ，数据保存在 `data/data.json`（`DATA_DIR` 可改目录）。

## 功能

- **提醒与草稿**：扫描报价有效期（到期前 72h），由 mock 模型生成草稿，同一报价同一轮次幂等，最多 3 轮、间隔 24h
- **发送前检查**：客户时区（当地 8-20 点才允许发送）与联系人缺失检查，拦截后记为 failed
- **防重复**：状态机 draft → sending → sent/failed，已发送或发送中的记录重复点击不会创建新邮件
- **失败恢复**：发送失败保留原文（subject/body 不变），仅记录错误；人工重试成功后最终来源记为 `manual`，自动发送记为 `auto`
- **状态筛选**：`GET /api/state?status=draft|sending|sent|failed`，前端下拉筛选

## API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/state?status=` | 报价/客户/跟进记录（可按状态筛选） |
| POST | `/api/reminders/run` | 扫描有效期，生成提醒与草稿 |
| POST | `/api/followups/{id}/send` | 人工发送（幂等） |
| POST | `/api/followups/{id}/retry` | 人工重试，来源记为 manual |
| POST | `/api/followups/auto-send` | 系统自动发送到期草稿，来源记为 auto |

## 测试

```sh
go test ./...
```

覆盖：提醒生成幂等、发送成功且不重复、无联系人拦截、时区拦截、
失败保留原文、人工重试记录最终来源。
