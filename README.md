# 研究笔记合并工具

勾选多篇研究笔记后，由本地 mock 模型生成按主题组织的合并稿，逐段保留每个观点的
原始笔记出处；支持接受段落、编辑、换主题、删除（可恢复），并把每次保存固化为
**新版本快照**，不覆盖原始笔记。

## 技术约束

- 仅使用 Go 1.24 标准库（`net/http` 的方法路由、`encoding/json` 等），无第三方依赖
- 前端为原生 HTML / CSS / JavaScript，无框架、无构建步骤、无外部 CDN
- 数据存于单个 JSON 文件，原子写入（临时文件 + rename）
- “模型”为本地 mock：中文二字词分词 + 主题别名打分聚类，无任何外部网络调用

## 运行

```bash
go run ./cmd/notemerger -addr :8080 -data data/notemerger.json -static web/static
```

浏览器打开 http://localhost:8080 。首次启动若数据文件不存在，会自动写入 5 篇
种子研究笔记。参数均可省略，默认值即上面的取值。

## 主要流程

1. 左侧勾选两篇及以上笔记，点击「生成合并稿」
2. mock 模型把每条观点按主题归类、主题内再聚合成段落，段落下列出全部来源
   （笔记标题 / 笔记 ID / 观点 ID / 原文）
3. 对段落可执行：接受/取消接受、就地编辑（出处不变）、换到已有主题或新主题、
   软删除/恢复
4. 「保存为新版本」生成不可变快照；「定稿」会先存快照再切换状态，可随时重新打开
5. 版本历史支持查看任意历史快照（只读）

## 不可变与版本设计

- 原始笔记只通过 `POST /api/notes` 追加，合并流程的任何操作都不回写笔记数据
- 合并稿生成时即落 `v1` 快照；后续保存/定稿追加新版本，旧版本整体深拷贝留存
- 删除是软删除（`deleted` 标记），数据保留并可恢复
- 单元测试与 HTTP 端到端测试均断言“操作前后原始笔记内容逐字不变”

## API 一览

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/health` | 健康检查与模型名 |
| GET/POST | `/api/notes` | 列表 / 新建笔记 |
| GET/POST | `/api/merges` | 合并稿列表 / 勾选笔记生成合并稿 |
| GET | `/api/merges/{id}` | 合并稿详情（含版本历史） |
| POST | `/api/merges/{id}/paragraphs/{pid}/accept` | 接受/取消接受 |
| POST | `/api/merges/{id}/paragraphs/{pid}/edit` | 编辑段落文字 |
| POST | `/api/merges/{id}/paragraphs/{pid}/delete` | 软删除 |
| POST | `/api/merges/{id}/paragraphs/{pid}/restore` | 恢复段落 |
| POST | `/api/merges/{id}/paragraphs/{pid}/move` | 换主题（已有或新建） |
| POST | `/api/merges/{id}/themes/{tid}/rename` | 重命名主题 |
| POST | `/api/merges/{id}/versions` | 保存新版本快照 |
| POST | `/api/merges/{id}/finalize` | 定稿（自动存新版本） |
| POST | `/api/merges/{id}/reopen` | 定稿后重新打开 |

## 目录结构

```
cmd/notemerger/     程序入口、静态资源挂载
internal/domain/    领域类型（笔记、观点、主题、段落、版本）
internal/store/     JSON 存储、原子写入、合并稿变更操作、种子数据
internal/model/     本地 mock 模型：分词、主题聚类、段落生成
internal/server/    HTTP 路由与请求处理
web/static/         原生前端页面
data/               运行期 JSON 数据（已 gitignore）
```

## 测试

```bash
go test ./...          # 单元 + HTTP 端到端
go test -race ./...    # 带竞态检测
```
