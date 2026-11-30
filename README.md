# 决策回溯

从会议与任务中构建「提出 → 决定 → 调整 → 废止」的决策关系网，处理被替代的决定与缺失日期。

## 功能

- **关系构建**：本地 mock 引擎扫描来源文本中的 `提出[主题]`、`决定[主题]`、`调整[主题]`、`废止[主题]` 语句，自动生成决策沿革
- **覆盖沿革**：新决定覆盖旧结论时记录 `supersedes` 关系，旧事件保留在沿革链中可查
- **日期冲突并列**：同一事件的多个日期来源（语句标注、来源日期、其他来源补充）并列展示并标记冲突，可裁定其一为准
- **缺失日期**：无日期来源的事件单独归入「缺失日期」区，排序可人工修复
- **用户操作**：修复排序、按来源（会议/任务）过滤时间线、保存决策依据；所有调整记录可一键恢复

## 运行

```sh
go run .          # 默认 :8080，可用 ADDR=:8091 覆盖
```

首次启动从 `data/sources.seed.json` 初始化，状态持久化到 `data/store.json`。

## 来源语句格式

```text
决定[发布窗口]: 改为每月15日发布 @日期=2026-03-12
日期[发布窗口]=2026-03-09   # 另一来源对该主题当前事件的日期补充
```

## API

- `GET /api/timeline?source=meeting|task` 时间线（可按来源过滤）
- `POST /api/reorder` 修复排序 `{eventId, toOrder, note}`
- `POST/GET/DELETE /api/rationales` 决策依据
- `POST /api/resolve-date` 裁定日期冲突 `{eventId, date, note}`
- `GET /api/adjustments`、`POST /api/adjustments/revert` 调整记录与恢复
- `POST /api/rebuild` 从来源重建关系
