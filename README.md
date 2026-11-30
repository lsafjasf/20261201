# 客户全渠道时间线

按事件时间（而非到达时间）合并邮件、工单、通话的全渠道客户时间线。

## 运行

```sh
go run .            # 默认监听 :8090，可用 ADDR=:8081 覆盖
go test ./...
```

打开 http://localhost:8090 查看界面。首次启动若 `data/events.json`
为空会自动载入演示数据（含乱序到达与多渠道重复上报）。

## 行为

- 乱序：事件按 `eventTime` 排序，到达顺序不影响时间线位置。
- 去重：`(customerId, dedupKey)` 唯一；多渠道重复上报合并为一条，
  渠道取并集，缺失渠道在界面上显示为空的虚线徽标。
- 阶段摘要：本地 mock 模型（`MockSummarizer`）只引用 `confirmed`
  事件，pending 事件需先确认。
- 筛选范围：`GET /api/timeline` 返回 `range.min/max`，随事件更新。

## API

- `GET /api/customers`
- `GET /api/timeline?customer=<id>`
- `GET /api/summary?customer=<id>`
- `POST /api/events`（上报，自动去重合并）
- `POST /api/events/{id}/confirm`
- `POST /api/seed`（重置并载入演示数据）
