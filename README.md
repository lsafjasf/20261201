# 商机风险雷达

面向销售场景的商机风险判断系统：综合沟通间隔、待办逾期、阶段回退、客户反馈四类信号，
由本地 mock 模型评分；新旧信号矛盾时并列展示而非取最高风险，销售可确认风险并记录处置，
阶段变化后自动重新计算，信号按发生时间排序。

## 技术栈

- Go 1.24 标准库（`net/http` 1.22+ 路由、`encoding/json`），无第三方依赖
- JSON 文件持久化（`data/store.json`，首次启动自动生成种子数据）
- 原生 HTML / JavaScript 前端（`static/`）

## 运行

```bash
go build -o riskradar . && ./riskradar
# 默认 http://localhost:8090 ，可用 ADDR=:8082 指定端口
```

## 测试

```bash
go test ./...
```

## API

- `GET  /api/opportunities` 商机列表 + 实时风险摘要
- `GET  /api/opportunities/{id}` 详情：评估（含冲突维度）、时间线信号、处置记录
- `POST /api/opportunities/{id}/stage` 变更阶段，回退时自动生成信号并重算
- `POST /api/opportunities/{id}/signals` 录入信号，mock 模型评分后重算
- `POST /api/signals/{id}/disposition` 确认风险 / 标记处置 / 忽略误报

## 冲突处理规则

同一维度（如客户反馈）的新旧信号结论矛盾时，该维度标记为 `conflict`，
信号按发生时间升序并列展示，不取最高风险，整体评估标记为「信号冲突」，
待销售人工确认或处置后再收敛。
