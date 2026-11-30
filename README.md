# 低分调查跟进系统

对低分调查反馈自动生成跟进任务，同一客户多轮反馈自动去重合并。

## 功能

- 低分反馈（评分 ≤ 6）自动创建跟进任务，提取主要原因、最近联系、已有承诺并生成跟进动作（本地规则 mock 模型）
- 同一客户已有未关闭任务时，重复反馈合并到原任务，不重复建任务
- 负责人变更时，未完成的跟进动作一并转移并记录
- 任务关闭后，新的低分反馈可重新打开原任务
- 跟进任务关联原始调查，支持添加备注、勾选完成动作

## 运行

```sh
go run .            # 默认 :8080
ADDR=:18090 go run . # 指定端口
```

打开 http://localhost:8080 使用页面；数据持久化在 `data/store.json`。

## 测试

```sh
go test ./...
```

## API

- `POST /api/surveys` 提交调查反馈（低分时返回 `created` / `merged` / `reopened`）
- `GET /api/surveys`、`GET /api/tasks`、`GET /api/tasks/{id}`
- `POST /api/tasks/{id}/notes` 添加备注
- `POST /api/tasks/{id}/close` 关闭任务
- `POST /api/tasks/{id}/owner` 变更负责人（转移未完成项）
- `POST /api/tasks/{id}/actions/{idx}` 切换动作完成状态
