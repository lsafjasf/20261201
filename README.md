# 回声台 · 客户异议应答工作台

面向课程销售顾问的本地应答工作台。系统按业务场景排序知识结果；同一问题存在多个政策版本时并列展示，不自动选择版本。销售采纳时会冻结应答快照、引用编号与政策版本；知识更新后，引用旧版的历史回复自动进入复核。

## 运行

```bash
go run . -addr :8080 -data data
```

打开 `http://localhost:8080`。仅使用 Go 1.24+ 标准库、JSON 文件和原生 HTML/CSS/JavaScript，不连接外部模型。

```bash
go test ./...
```

## 核心流程

- 本地 Mock 按关键词、问题相似度与场景优先级排序匹配结果。
- `question_id` 相同且存在多个已发布版本时，结果标记为冲突并完整并列返回。
- 采纳记录保留 `reference`、`policy_version`、应答快照、客户原话和知识更新时间。
- 发布知识新版后，旧版本归档，引用旧版的采纳记录变为「待复核」，原快照不被覆盖。
- 候选应答必须关联明确的引用版本，保存提交时间并等待知识运营审核。

## 数据文件

- `data/scenarios.json`：场景与排序权重
- `data/knowledge.json`：知识问题、政策版本与引用编号
- `data/adoptions.json`：销售采纳记录与复核状态
- `data/candidates.json`：销售提交的应答候选

所有写操作通过临时文件替换方式原子写入，重启后仍然保留。

## HTTP API

| 方法 | 路径 | 作用 |
| --- | --- | --- |
| `GET` | `/api/bootstrap` | 初始化场景、知识、记录和统计 |
| `POST` | `/api/match` | 按场景匹配客户异议 |
| `POST` | `/api/adoptions` | 采纳指定知识版本 |
| `POST` | `/api/adoptions/{id}/review` | 记录历史回复复核 |
| `POST` | `/api/candidates` | 提交应答候选 |
| `POST` | `/api/knowledge/{questionID}/publish` | 发布知识新版本 |
