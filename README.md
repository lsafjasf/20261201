# 客户会议预约系统

跨日历、跨时区的客户会议预约 demo。技术栈：Go 1.24 标准库 + JSON 文件持久化 + 原生 HTML/JavaScript；模型（时隙推荐）与日历服务均为本地 mock。

## 功能

- **候选时隙推荐**：mock 模型工具按 30 分钟网格枚举时隙，逐个标注每位参与人的日历冲突、准备时间（prep buffer）和是否超出其本地工作时间（07:00–22:00，按各自时区、跳过周末）。
- **多日历 / 多时区**：mock 日历工具内置 5 位参与人（Asia/Shanghai、America/New_York、Europe/London），预约成功后向每位参与人的日历写入"准备时段 + 会议"两个忙碌块。
- **提交前二次校验**：用户选定时隙后，创建/改期接口在提交时重新检查占用；若已被抢占返回 `409 slot_unavailable` 及冲突详情，前端保留原表单输入并刷新时隙列表供改选。
- **改期同步议程**：改期接口重新校验后更新预约，并同步更新议程记录的 `meetingStart`。
- **取消预约**：取消后释放所有参与人日历上的占用块。

## 运行

```sh
go run .            # 默认监听 :8080，数据写入 ./data
```

环境变量：`ADDR`（监听地址）、`DATA_DIR`（JSON 数据目录）。打开 http://localhost:8080 使用。

## API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/participants` | mock 参与人目录（含日历时区） |
| POST | `/api/slots` | 候选时隙，附带冲突与准备时间标注 |
| POST | `/api/bookings` | 创建预约（提交时二次校验，冲突返回 409） |
| GET | `/api/bookings` | 预约记录（含议程） |
| POST | `/api/bookings/{id}/reschedule` | 改期（二次校验 + 议程同步） |
| POST | `/api/bookings/{id}/cancel` | 取消预约并释放日历占用 |

## 结构

- `main.go` / `handlers.go`：HTTP 服务与接口
- `model.go`：mock 模型工具（时隙枚举、工作时间/冲突评估）
- `calendar.go`：mock 日历工具（free/busy、忙碌块读写）
- `store.go` / `types.go`：JSON 文件存储与数据模型
- `static/`：原生 HTML/JS 单页前端
