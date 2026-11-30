# CSV 数据分析 Web 应用

用自然语言提问分析 CSV：系统生成字段映射与查询计划，确认（可修改查询条件）后执行筛选汇总，以表格呈现结果，支持继续追问与结果保存。引用的列不存在时停止执行并提示原因。

## 技术栈

- 服务端：Go 1.24 标准库（`net/http` / `encoding/json` / `encoding/csv`），无第三方依赖
- 状态存储：JSON 文件（`data/datasets`、`data/sessions`、`data/results`）
- 前端：原生 HTML / JavaScript（`static/`）
- 模型：本地确定性 mock（`mockmodel.go`），将问题解析为字段映射 + 查询计划

## 运行

```sh
go run .            # 监听 :8080，状态写入 ./data
# 或自定义：ADDR=:9000 DATA_DIR=/var/data go run .
```

打开 http://localhost:8080 ，上传 CSV（可先用仓库里的 `sample.csv`），然后提问，例如：

- `每个城市的销售额总和，只要客户年龄大于30的`
- `每个类别的平均客户年龄，按降序，前3个`
- `服装类有多少条记录`

## 流程与 API

1. `POST /api/datasets` 上传 CSV（请求体为 CSV 内容，`?name=` 命名）
2. `POST /api/sessions` 基于数据集创建会话
   `POST /api/sessions/{id}/plan` 提问 → 字段映射 + 查询计划（前端可编辑条件）
3. `POST /api/sessions/{id}/execute` 确认执行 → 表格结果；列不存在返回 422 并说明原因
4. `POST /api/sessions/{id}/save` 保存结果；`GET /api/results` 查看已保存结果
5. 同一会话内可继续追问，每轮独立生成计划并保留历史

## 测试

```sh
go test ./...
```
