# FAQ 增量聚类

基于 Go 1.24 标准库 + JSON 文件 + 原生 HTML/JavaScript 的 FAQ 增量聚类系统，
模型通过本地确定性 mock（`internal/mock`）调用，无任何外部依赖。

## 运行

```sh
go run . -addr :8080 -data data
# 打开 http://localhost:8080
```

## 测试

```sh
go test ./...
```

## 特性

- **增量导入**：新问题优先按余弦相似度归入现有主题；无法稳定归类
  （相似度不足或与多个主题相近）时自动创建候选组，候选组可人工转正。
- **人工操作稳定**：合并、拆分、人工改名只影响现有问题归属，后续导入
  绝不移动已有问题、不覆盖人工命名，因此人工调整在下次导入后保持不变。
- **去重**：按问题 ID 和规范化文本哈希双重去重，同一问题不会重复计数。
- **历史回退**：每次变更（导入/合并/拆分/改名/转正）生成版本快照，
  可回退到任意保留的版本；回退本身也是可撤销的新版本。
- **失败安全**：单次导入在内存中整体构建，任一步失败（可用文本
  `__FAIL__` 模拟模型故障）都不会写入磁盘，已有分组不受影响；
  状态文件通过临时文件 + 原子 rename 更新。

## API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/state` | 当前分组全量状态 |
| POST | `/api/import` | 增量导入 `{questions:[{id,text}]}` |
| POST | `/api/groups/merge` | 合并 `{targetId,sourceIds,name?}` |
| POST | `/api/groups/split` | 拆分 `{groupId,questionIds,name?}` |
| POST | `/api/groups/rename` | 人工改名 `{groupId,name}` |
| POST | `/api/groups/promote` | 候选组转正 `{groupId}` |
| GET | `/api/history` | 版本历史 |
| POST | `/api/rollback` | 回退 `{version}` |

## 数据布局

```
data/
  state.json        # 当前状态（原子更新）
  history.json      # 变更日志
  history/v<N>.json # 每个版本的完整快照（保留最近 50 个）
```

示例导入数据见 `samples/batch1.json`、`samples/batch2.json`。
