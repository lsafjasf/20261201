# 销售线索评分系统（leadscore）

处理销售线索的**重复合并**与**评分漂移**问题。技术栈：Go 1.24 标准库、
单个 JSON 文件持久化、原生 HTML/JavaScript 前端、本地 mock 评分模型，
无任何第三方依赖。

## 运行

```bash
go run .                         # 默认 :8080，数据文件 data/leads.json
go run . -addr :9000 -data /tmp/leads.json
go run . -reset                  # 清空并重新播种 8 条示例线索
```

浏览器打开 `http://localhost:8080`。首次启动若数据文件不存在会自动播种示例数据。

## 功能与实现

- **重复线索检测与合并**
  - 归一化匹配：公司名去除 `Inc./Ltd/科技` 等后缀与标点；邮箱小写；电话只留数字并去 `86` 国家码（`internal/model/normalize.go`）
  - 并查集按“同公司 / 同邮箱 / 同电话”连通分组（`internal/service/duplicates.go`）
  - 合并时来源字段做并集保留，文本字段补空、数值属性取优；被并线索标记 `merged` 并指向保留线索
  - 每次合并保存保留线索与被并线索的**完整快照**，撤销按快照还原；合并与撤销均记录操作人、时间和备注（`internal/service/merge.go`）
- **评分漂移**
  - mock 模型输出 8 个因子的逐项得分（`internal/model/model.go`），重算时对比前后因子，按变化绝对值降序生成触发原因
  - 评分变化绝对值超过可配置阈值（默认 15）即标记漂移事件，历史中可查原因；前端用原生 SVG 画评分趋势折线，漂移点标红、人工点标橙
- **人工改分冻结**
  - 人工改分后线索进入冻结，属性更新的自动重算被拒绝（409）；需“明确重算”或“解冻”后模型才会再次改分，冻结持续到下次明确更新
- **持久化**
  - 读写均在互斥锁内；写盘先落 `.tmp` 再 `rename` 原子替换，避免半写文件

## 主要 HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/leads` | 线索列表 |
| POST | `/api/leads` | 创建线索（自动初始评分） |
| GET | `/api/leads/{id}` | 线索详情（含因子明细与评分历史） |
| PATCH | `/api/leads/{id}` | 更新属性；冻结线索需 `explicitRescore:true` |
| POST | `/api/leads/{id}/rescore` | 明确模型重算并解冻 |
| POST | `/api/leads/{id}/manual-score` | 人工改分（0-100）并冻结 |
| POST | `/api/leads/{id}/unfreeze` | 仅解冻 |
| GET | `/api/duplicates` | 疑似重复分组 |
| POST | `/api/merges` | 合并（`survivorId` 可空，自动择优） |
| GET | `/api/merges` | 合并审计记录 |
| POST | `/api/merges/{id}/undo` | 按快照撤销合并 |
| GET/PUT | `/api/config` | 读取 / 更新漂移阈值 |

所有写操作的请求体都接受 `operator` 字段记录操作人。

## 测试

```bash
go test ./...
```

覆盖归一化规则、冻结拦截、漂移原因生成、重复检测、合并-撤销往返与 JSON 持久化重开。
