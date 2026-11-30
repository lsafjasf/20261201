package store

import "time"

func nowText() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// SeedArticle 构造首次启动时的示例文章（含引用标记，便于展示覆盖检查）。
func SeedArticle() (string, string) {
	title := "本地 mock 模型驱动的摘要工作台"
	body := `摘要系统需要在用户切换摘要长度时重新选择句子。[1]
短摘要只保留核心结论，标准摘要覆盖背景与结果，要点列表拆分独立事实。[2]
事实核查会比对摘要与正文的词条和数字，发现冲突时给出提示。[3]
引用覆盖统计正文中的引用标记有多少进入了当前摘要。[4]
正文更新后，未锁定的摘要会自动重算，锁定版本保持不变并标记为过期。[5]
多个长度版本可以并排比较，差异以新增和删除片段高亮展示。[6]
前端在视图切换时保留每个版本未保存的编辑内容，避免丢失编辑状态。[7]`
	return title, body
}
