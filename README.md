# 20261201

Repository initialized for 20261201.

## 相关资料推荐系统

基于 Go 1.24 标准库 + JSON 文件存储 + 原生 HTML/JavaScript 的推荐 demo，
模型能力（embedding / 差异摘要）由本地 mock 提供，接口形态与真实模型一致。

### 运行

```sh
go run .            # 默认 :8080
PORT=8090 go run .  # 指定端口
```

打开 http://localhost:8080 即可使用。

### 推荐策略

- 综合打分：`0.55*相关度 + 0.25*新鲜度 + 0.20*(1-重复度)`，不按单一相似度排序
- 重复控制：与已读内容相似度 ≥ 0.92 的近重复文档直接排除
- 多样性：MMR 贪心重排 + 同一主题每页最多 2 条，避免主题过度集中
- 可解释：每条推荐给出命中段落（与用户画像最相似的段落）和与已读内容的不同点
- 反馈即时生效：固定置顶；忽略 / 标记无关立即从候选排除，无关样本还会负向回写用户画像

### API

- `GET /api/recommendations?limit=8` 推荐列表
- `POST /api/feedback` `{id, action: pin|unpin|ignore|irrelevant|reset}`
- `POST /api/read` `{id}` 标记已读
- `GET /api/reads` 已读历史

### 测试

```sh
go test ./...
```
