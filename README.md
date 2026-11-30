# 表格对话

一个只依赖 Go 1.24 标准库、JSON 文件与原生 HTML/CSS/JavaScript 的自然语言表格操作工具。模型使用本地确定性 Mock，不调用任何外部服务。

## 运行

```bash
go run . -addr :8080
```

浏览器打开 <http://localhost:8080>。首次启动会自动创建一张示例销售表；CSV 表格、计划与版本快照保存在 `data/` 下。

可选参数：

```bash
go run . -addr :9000 -data ./workspace-data
```

`ADDR`、`DATA_DIR` 环境变量也可提供默认值。

## 操作闭环

1. 在左侧选择已有 CSV，或导入新的 UTF-8 CSV（最大 5 MB）。
2. 输入需求，例如：`按部门汇总销售额并增加占比列`。
3. 系统返回操作步骤、字段绑定和最多 8 行示例结果。
4. 点击“确认并应用”后生成新版本；当前数据与版本历史立即更新。
5. 点击“撤销上一步”回到上一版本。

安全性校验：

- 缺少分组列或汇总列时返回 `needs_input`，界面要求选择字段后重新规划。
- 需求里明确写了不存在的列时返回 `invalid`，不展示预览，也不允许应用。
- 计划绑定生成时的表格版本；如果预览后表格已变化，应用会返回 `409` 并要求重新规划。
- 应用时服务端重新校验计划并重新计算，不能只依赖前端预览结果。

当前 Mock 支持“按字段分组求和”，并可附加百分比占比列。示例数据上的预期结果为：

| 部门 | 销售额 | 占比 |
| --- | ---: | ---: |
| 华东 | 25700.5 | 37.03% |
| 华南 | 27700 | 39.91% |
| 华北 | 16000 | 23.05% |

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/tables` | 表格列表 |
| `POST` | `/api/tables` | JSON 导入：`{"name":"...","csv":"..."}`；也支持 multipart 字段 `file`、`name` |
| `GET` | `/api/tables/{id}` | 当前快照与版本历史 |
| `POST` | `/api/tables/{id}/plan` | 生成计划：`{"prompt":"...","answers":{}}` |
| `POST` | `/api/tables/{id}/apply` | 应用计划：`{"planId":"..."}` |
| `POST` | `/api/tables/{id}/undo` | 撤销最近一次应用 |
| `GET` | `/api/tables/{id}/export` | 导出当前版本 CSV |

计划响应状态：

- `ready`：包含 `plan`、`preview`、`planId`。
- `needs_input`：包含 `questions`，不含预览。
- `invalid`：包含 `errors`，不含预览或计划。

## 存储

- `data/tables/{id}.json`：表的全部版本快照、操作计划和来源提示词。
- `data/plans/{id}.json`：已预览但尚未应用的计划，应用成功后删除。
- 写入使用临时文件加原子重命名；所有文件访问由进程内互斥锁串行化。

## 验证

```bash
go test ./...
go vet ./...
go build -o tabletalk .
```

测试覆盖正常计划、缺字段追问、列不存在时停止预览、上传与导出、JSON 持久化，以及“计划 → 应用 → 撤销 / 版本冲突”的完整 HTTP 闭环。
